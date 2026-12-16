package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.grpc.client.MediaGrpcClient;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.service.AfterSalePayoutHoldService.HoldReason;
import io.github.will413028.hawkr.aftersales.service.AfterSalePayoutHoldService.PayoutHold;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAppealState;
import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.time.LocalDateTime;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class AfterSalePayoutHoldBoundaryTest {
    private static final String ORDER_NO = "O3262BND";
    private static final String CASE_NO = "AS-BND";
    private static final int DEADLINE_HOURS = 72;
    private static final int GRACE_MINUTES = 15;

    @Mock private AfterSaleCaseMapper caseMapper;

    private AfterSalePayoutHoldService service;

    @BeforeEach
    void setUp() {
        service = newService(GRACE_MINUTES);
    }

    private AfterSalePayoutHoldService newService(int graceMinutes) {
        AfterSalesProperties props = new AfterSalesProperties();
        props.getAppeal().setDeadlineHours(DEADLINE_HOURS);
        props.getAppeal().setPayoutHoldGraceMinutes(graceMinutes);
        return new AfterSalePayoutHoldService(caseMapper, props);
    }

    private void givenReleaseInstantAt(long offsetMillis, int graceMinutes) {
        LocalDateTime lastRejectedAt = DateTimeUtils.nowUtc()
                .plusNanos(offsetMillis * 1_000_000L)
                .minusMinutes(graceMinutes)
                .minusHours(DEADLINE_HOURS);
        AfterSaleCaseEntity c = new AfterSaleCaseEntity();
        c.setCaseNo(CASE_NO);
        c.setOrderNo(ORDER_NO);
        c.setStatus(AfterSaleCaseStatus.REJECTED.value());
        c.setAppealState(AfterSaleAppealState.NONE.value());
        c.setLastRejectedAt(lastRejectedAt);
        when(caseMapper.selectList(any())).thenReturn(List.of(c));
        current = c;
    }

    private AfterSaleCaseEntity current;

    private void nobodyHoldsLock() {
        when(caseMapper.tryLockCaseForPayoutRelease(anyString()))
                .thenAnswer(inv -> current);
    }

    @Test
    @DisplayName("deadline − 1ms / deadline / deadline + 1ms ⇒ 三者皆在 grace 內 ⇒ 一律有時間界 hold")
    void aroundDeadline_alwaysHeldWithBound() {
        nobodyHoldsLock();
        for (long deltaMillis : new long[]{-1L, 0L, +1L}) {
            givenReleaseInstantAt(GRACE_MINUTES * 60_000L - deltaMillis, GRACE_MINUTES);

            PayoutHold hold = service.getPayoutHold(ORDER_NO);
            assertTrue(hold.hold(), "deadline 偏移 " + deltaMillis + "ms：仍在 grace 內，必須擋");
            assertEquals(HoldReason.APPEAL_WINDOW_OPEN, hold.reason());
            assertTrue(hold.holdUntil() != null, "窗內的 hold 必須帶時間界（否則賣家款項無到期日）");
        }
    }

    @Test
    @DisplayName("grace 邊界：尚未跨過 ⇒ 有時間界 hold；已跨過 ⇒ 才輪到持鎖探測決定")
    void graceBoundary_beforeAndAfter() {
        nobodyHoldsLock();

        givenReleaseInstantAt(2_000L, GRACE_MINUTES);
        PayoutHold before = service.getPayoutHold(ORDER_NO);
        assertTrue(before.hold(), "尚未跨過 deadline+grace ⇒ 必須擋");
        assertEquals(HoldReason.APPEAL_WINDOW_OPEN, before.reason());

        givenReleaseInstantAt(-1L, GRACE_MINUTES);
        PayoutHold after = service.getPayoutHold(ORDER_NO);
        assertFalse(after.hold(), "已跨過 deadline+grace 且無人持鎖 ⇒ 放行，不得永久卡住賣家款項");
        assertEquals(HoldReason.NONE, after.reason());
    }

    @Test
    @DisplayName("在每一個『可放行』的時點上，真正決定放不放行的都是持鎖探測，不是 grace 的長度")
    void atEveryReleasableInstant_lockProbeStillDecides() {
        for (int grace : new int[]{0, 1, GRACE_MINUTES, 24 * 60}) {
            for (long pastMillis : new long[]{-1L, -60_000L, -30L * 24 * 3600_000L}) {
                AfterSalePayoutHoldService svc = newService(grace);
                givenReleaseInstantAt(pastMillis, grace);

                when(caseMapper.tryLockCaseForPayoutRelease(anyString())).thenReturn(null);
                PayoutHold locked = svc.getPayoutHold(ORDER_NO);
                assertTrue(locked.hold(),
                        "grace=" + grace + "m、超出 " + (-pastMillis) + "ms：持鎖時必須擋");
                assertEquals(HoldReason.APPEAL_IN_FLIGHT, locked.reason());
                assertNull(locked.holdUntil());

                when(caseMapper.tryLockCaseForPayoutRelease(anyString())).thenAnswer(inv -> current);
                assertFalse(svc.getPayoutHold(ORDER_NO).hold(),
                        "grace=" + grace + "m：無人持鎖時必須放行（斷言要有鑑別力）");
            }
        }
    }

    @Test
    @DisplayName("submitAppeal 交易內的 media RPC 必須有有限 deadline——否則 case row lock 持有時間無上界")
    void mediaCallInsideAppealTransactionIsBounded() {
        assertTrue(MediaGrpcClient.MEDIA_DEADLINE_SEC > 0,
                "MEDIA_DEADLINE_SEC 必須為正數（0 或負數 = 無界）。"
                        + "EvidenceService.finalizeAndInsert 跑在 submitAppeal 的 @Transactional 內，"
                        + "且位於『申訴資格已確立（case row 已持鎖）→ commit』之間："
                        + "無 deadline ⇒ 鎖持有時間無上界 ⇒ 撥款被無限期推遲。");
        assertTrue(MediaGrpcClient.MEDIA_DEADLINE_SEC <= 60,
                "調大之前先想清楚：這個值直接決定『撥款最多被一筆在途申訴拖延多久』的上界。");
    }
}
