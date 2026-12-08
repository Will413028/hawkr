package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.common.config.MyBatisPlusAutoConfiguration;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.mybatis.spring.annotation.MapperScan;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.SpringBootConfiguration;
import org.springframework.boot.autoconfigure.EnableAutoConfiguration;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.context.annotation.Import;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.PreparedStatement;
import java.sql.Statement;
import java.time.LocalDateTime;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

@Testcontainers
@SpringBootTest(classes = AfterSalePayoutHoldLockProtocolIT.TestBoot.class)
@Tag("integration")
class AfterSalePayoutHoldLockProtocolIT {
    private static final String CASE_NO = "AS-P0-LOCK";
    private static final String ORDER_NO = "O-P0-LOCK";

    @Container
    static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:15-alpine")
            .withDatabaseName("aftersales_test").withUsername("test").withPassword("test")
            .withEnv("TZ", "UTC").withEnv("PGTZ", "UTC");

    @DynamicPropertySource
    static void props(DynamicPropertyRegistry r) {
        r.add("spring.datasource.url", POSTGRES::getJdbcUrl);
        r.add("spring.datasource.username", POSTGRES::getUsername);
        r.add("spring.datasource.password", POSTGRES::getPassword);
        r.add("spring.datasource.driver-class-name", () -> "org.postgresql.Driver");
        r.add("hawkr.db.bootstrap.enabled", () -> "false");
        r.add("spring.flyway.enabled", () -> "false");
        r.add("hawkr.tsid.enabled", () -> "false");
        r.add("grpc.server.port", () -> "-1");
        r.add("spring.cloud.nacos.discovery.enabled", () -> "false");
        r.add("spring.cloud.discovery.enabled", () -> "false");
        r.add("spring.cloud.service-registry.auto-registration.enabled", () -> "false");
    }

    @BeforeAll
    static void migrate() {
        Flyway.configure()
                .dataSource(POSTGRES.getJdbcUrl(), POSTGRES.getUsername(), POSTGRES.getPassword())
                .locations("classpath:db/migration").load().migrate();
    }

    @SpringBootConfiguration
    @EnableAutoConfiguration
    @Import(MyBatisPlusAutoConfiguration.class)
    @MapperScan("io.github.will413028.hawkr.aftersales.mapper")
    static class TestBoot {}

    @Autowired private AfterSaleCaseMapper mapper;
    @Autowired private JdbcTemplate jdbc;
    @Autowired private TransactionTemplate txTemplate;

    private AfterSalePayoutHoldService payoutHold;
    private Connection appealTx;

    @BeforeEach
    void setUp() throws Exception {
        jdbc.execute("TRUNCATE TABLE aftersale_cases RESTART IDENTITY CASCADE");
        payoutHold = new AfterSalePayoutHoldService(mapper, new AfterSalesProperties());
        appealTx = DriverManager.getConnection(
                POSTGRES.getJdbcUrl(), POSTGRES.getUsername(), POSTGRES.getPassword());
        appealTx.setAutoCommit(false);
    }

    @AfterEach
    void tearDown() throws Exception {
        if (appealTx != null && !appealTx.isClosed()) {
            appealTx.rollback();
            appealTx.close();
        }
    }

    @Test
    @DisplayName("P0：申訴交易在途（已通過 A3、持鎖未 commit）期間，撥款閘門一律不放行——不論過了多久")
    void gateNeverReleasesWhileAppealTransactionIsInFlight() throws Exception {
        insertRejectedCase(DateTimeUtils.nowUtc().minusHours(100));

        assertFalse(payoutHold.getPayoutHold(ORDER_NO).hold(),
                "前提：窗（含 grace）早已過，無在途申訴時必須放行");

        lockCaseRowInAppealTransaction();

        AfterSalePayoutHoldService.PayoutHold duringAppeal = payoutHold.getPayoutHold(ORDER_NO);
        assertTrue(duringAppeal.hold(),
                "P0 核心：有交易正壓在這一列上（可能已通過 A3）⇒ 撥款絕對不可放行");
        assertEquals(AfterSalePayoutHoldService.HoldReason.APPEAL_IN_FLIGHT, duringAppeal.reason());
        assertNull(duringAppeal.holdUntil(), "在途申訴無可預期結束時點 ⇒ 無時間界，推遲後重問");

        assertEquals(1, markAppealedInAppealTransaction(),
                "買家權利不得縮減：通過 A3 之後不論交易跑多久，申訴都必須寫得進去");
        appealTx.commit();

        AfterSalePayoutHoldService.PayoutHold afterCommit = payoutHold.getPayoutHold(ORDER_NO);
        assertTrue(afterCommit.hold(), "申訴已成立 ⇒ 撥款仍不得放行");
        assertEquals(AfterSalePayoutHoldService.HoldReason.ACTIVE_CASE, afterCommit.reason());
        assertNull(afterCommit.holdUntil());

    }

    @Test
    @DisplayName("P0 另一半：在途申訴 rollback 之後，閘門恢復放行（不會因為探測而永久卡死）")
    void gateResumesReleaseAfterAppealTransactionRollsBack() throws Exception {
        insertRejectedCase(DateTimeUtils.nowUtc().minusHours(100));
        lockCaseRowInAppealTransaction();
        assertTrue(payoutHold.getPayoutHold(ORDER_NO).hold(), "持鎖期間擋住");

        appealTx.rollback();

        assertFalse(payoutHold.getPayoutHold(ORDER_NO).hold(),
                "鎖釋放且申訴未落地 ⇒ 必須恢復放行");
    }

    @Test
    @DisplayName("探測不得等待：持鎖者存在時閘門必須立刻返回（否則耗時會灌進撥款 worker 的租約下界）")
    void probeIsNonBlocking() throws Exception {
        insertRejectedCase(DateTimeUtils.nowUtc().minusHours(100));
        lockCaseRowInAppealTransaction();

        long startNanos = System.nanoTime();
        assertTrue(payoutHold.getPayoutHold(ORDER_NO).hold());
        long elapsedMillis = (System.nanoTime() - startNanos) / 1_000_000L;

        assertTrue(elapsedMillis < 2_000,
                "閘門必須非阻塞（實際 " + elapsedMillis + "ms）：等待會讓持鎖者的耗時進入"
                        + "《多副本排程搶佔規範》§三第 5 步的租約下界算式，兩個 pod 就可能同時撥款");
    }

    @Test
    @DisplayName("對照：窗內的 case 本來就擋（有時間界），與持鎖探測無關")
    void withinWindow_stillBoundedHold() {
        insertRejectedCase(DateTimeUtils.nowUtc().minusHours(71));
        AfterSalePayoutHoldService.PayoutHold h = payoutHold.getPayoutHold(ORDER_NO);
        assertTrue(h.hold(), "窗內必須擋");
        assertEquals(AfterSalePayoutHoldService.HoldReason.APPEAL_WINDOW_OPEN, h.reason());
        assertTrue(h.holdUntil() != null, "窗內的 hold 有到期日");
    }

    @Test
    @DisplayName("P0 端到端：兩端都走 production mapper 方法——submitAppeal 的持鎖讀真的鎖得住，閘門的探測真的偵測得到")
    void productionMapperMethodsFormTheProtocol() throws Exception {
        insertRejectedCase(DateTimeUtils.nowUtc().minusHours(100));

        CountDownLatch locked = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        ExecutorService pool = Executors.newSingleThreadExecutor();
        try {
            Future<AfterSaleCaseEntity> appealTxTask = pool.submit(() -> txTemplate.execute(status -> {
                AfterSaleCaseEntity held = mapper.selectByCaseNoForUpdate(CASE_NO);
                locked.countDown();
                try {
                    release.await(30, TimeUnit.SECONDS);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
                return held;
            }));

            assertTrue(locked.await(10, TimeUnit.SECONDS), "持鎖讀應在 10 秒內完成");

            AfterSalePayoutHoldService.PayoutHold duringAppeal = payoutHold.getPayoutHold(ORDER_NO);
            assertTrue(duringAppeal.hold(),
                    "production 的 selectByCaseNoForUpdate 必須真的持有 row lock，"
                            + "且 production 的 tryLockCaseForPayoutRelease 必須偵測得到");
            assertEquals(AfterSalePayoutHoldService.HoldReason.APPEAL_IN_FLIGHT, duringAppeal.reason());

            release.countDown();
            AfterSaleCaseEntity held = appealTxTask.get(30, TimeUnit.SECONDS);

            assertEquals(CASE_NO, held.getCaseNo());
            assertEquals("60", held.getStatus());
            assertEquals("0", held.getAppealState());
            assertTrue(held.getLastRejectedAt() != null, "last_rejected_at 必須映射得到（申訴截止的起算點）");
        } finally {
            release.countDown();
            pool.shutdownNow();
        }

        assertFalse(payoutHold.getPayoutHold(ORDER_NO).hold(), "鎖釋放後必須恢復放行");
    }

    private void lockCaseRowInAppealTransaction() throws Exception {
        try (Statement st = appealTx.createStatement()) {
            st.execute("SELECT * FROM aftersale_cases WHERE case_no = '" + CASE_NO + "' FOR UPDATE");
        }
    }

    private int markAppealedInAppealTransaction() throws Exception {
        try (PreparedStatement ps = appealTx.prepareStatement("""
                UPDATE aftersale_cases
                   SET appeal_state = '10', appeal_submitted_at = now(),
                       appeal_reason = 'P0', appeal_description = 'lock protocol IT'
                 WHERE case_no = ? AND status IN ('60', '33') AND appeal_state = '0'
                """)) {
            ps.setString(1, CASE_NO);
            return ps.executeUpdate();
        }
    }

    private void insertRejectedCase(LocalDateTime rejectedAt) {
        jdbc.update("""
                INSERT INTO aftersale_cases
                  (id, case_no, order_no, buyer_id, store_id, status, reason, description,
                   refundable_amount, appeal_state, last_rejected_at, created_at)
                VALUES (?, ?, ?, 1, 1, '60', '1101', 'p0 lock protocol', 100, '0', ?, now())
                """, Math.abs(CASE_NO.hashCode()), CASE_NO, ORDER_NO, rejectedAt);
    }
}
