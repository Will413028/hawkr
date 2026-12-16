package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.autoconfigure.MybatisPlusAutoConfiguration;
import io.github.will413028.hawkr.common.config.MyBatisPlusAutoConfiguration;
import io.github.will413028.hawkr.order.checkout.OrderPolicyResolver;
import io.github.will413028.hawkr.order.checkout.OrderPolicySnapshot;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.mybatis.spring.annotation.MapperScan;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.SpringBootConfiguration;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.autoconfigure.flyway.FlywayAutoConfiguration;
import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;
import org.springframework.boot.autoconfigure.jdbc.DataSourceTransactionManagerAutoConfiguration;
import org.springframework.boot.autoconfigure.jdbc.JdbcTemplateAutoConfiguration;
import org.springframework.boot.autoconfigure.sql.init.SqlInitializationAutoConfiguration;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;

import java.time.LocalDateTime;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(classes = OrderPolicySnapshotPersistenceIT.MinimalConfig.class)
@Testcontainers
@Tag("integration")
class OrderPolicySnapshotPersistenceIT {
    @Container
    static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine")
            .withDatabaseName("order_policy_snapshot_test")
            .withUsername("test")
            .withPassword("test")
            .withEnv("TZ", "UTC")
            .withEnv("PGTZ", "UTC");

    @DynamicPropertySource
    static void registerProps(DynamicPropertyRegistry registry) {
        registry.add("spring.datasource.url", POSTGRES::getJdbcUrl);
        registry.add("spring.datasource.username", POSTGRES::getUsername);
        registry.add("spring.datasource.password", POSTGRES::getPassword);
        registry.add("spring.datasource.driver-class-name", () -> "org.postgresql.Driver");
        registry.add("spring.flyway.url", POSTGRES::getJdbcUrl);
        registry.add("spring.flyway.user", POSTGRES::getUsername);
        registry.add("spring.flyway.password", POSTGRES::getPassword);
        registry.add("spring.flyway.enabled", () -> "true");
        registry.add("spring.flyway.locations", () -> "classpath:db/migration");
        registry.add("spring.flyway.baseline-on-migrate", () -> "false");
    }

    @SpringBootConfiguration
    @ImportAutoConfiguration({
            DataSourceAutoConfiguration.class,
            DataSourceTransactionManagerAutoConfiguration.class,
            JdbcTemplateAutoConfiguration.class,
            SqlInitializationAutoConfiguration.class,
            FlywayAutoConfiguration.class,
            MybatisPlusAutoConfiguration.class,
            MyBatisPlusAutoConfiguration.class
    })
    @MapperScan("io.github.will413028.hawkr.order.repository")
    static class MinimalConfig {
    }

    @Autowired
    private OrderRepository orderRepository;

    @Autowired
    private JdbcTemplate jdbc;

    private final OrderPolicyResolver resolver = new OrderPolicyResolver();

    @BeforeEach
    void reset() {
        jdbc.update("DELETE FROM orders WHERE order_no LIKE 'ITPOL%'");
    }

    @Test
    @DisplayName("結帳採用的政策五欄逐欄等於 resolver 輸出，且不是 DB DEFAULT")
    void checkoutOrderPersistsResolvedPolicy() {
        assertPersisted("ITPOL0001");
    }

    @Test
    @DisplayName("沒有人寫政策欄時 DB 會落 DEFAULT——這是本測試要防的失效本身，先證明它真的會發生")
    void withoutExplicitWriteTheRowFallsBackToDbDefault() {
        OrderEntity order = baseOrder("ITPOL9999");
        orderRepository.insert(order);

        Map<String, Object> row = readPolicy("ITPOL9999");
        assertThat(row.get("fulfillment_mode")).isEqualTo("SELLER_MANAGED");
        assertThat(row.get("policy_version")).isEqualTo("v0-legacy");
    }

    private void assertPersisted(String orderNo) {
        OrderPolicySnapshot policy = resolver.resolve();

        OrderEntity order = baseOrder(orderNo);
        order.setCommerceModel(policy.commerceModel());
        order.setCollectionModel(policy.collectionModel());
        order.setFulfillmentMode(policy.fulfillmentMode());
        order.setInvoiceModel(policy.invoiceModel());
        order.setPolicyVersion(policy.policyVersion());
        orderRepository.insert(order);

        Map<String, Object> row = readPolicy(orderNo);

        assertThat(row.get("commerce_model")).isEqualTo("SELLER_DIRECT");
        assertThat(row.get("collection_model")).isEqualTo("SELLER_MERCHANT");
        assertThat(row.get("fulfillment_mode")).isEqualTo("SELLER_MANAGED");
        assertThat(row.get("invoice_model")).isEqualTo("SELLER_TO_BUYER");
        assertThat(row.get("policy_version")).isEqualTo("v1-foundation");

        assertThat(row.get("commerce_model")).isEqualTo(policy.commerceModel());
        assertThat(row.get("collection_model")).isEqualTo(policy.collectionModel());
        assertThat(row.get("fulfillment_mode")).isEqualTo(policy.fulfillmentMode());
        assertThat(row.get("invoice_model")).isEqualTo(policy.invoiceModel());
        assertThat(row.get("policy_version")).isEqualTo(policy.policyVersion());
    }

    private Map<String, Object> readPolicy(String orderNo) {
        return jdbc.queryForMap("""
                SELECT commerce_model, collection_model, fulfillment_mode,
                       invoice_model, policy_version
                  FROM orders WHERE order_no = ?
                """, orderNo);
    }

    private static OrderEntity baseOrder(String orderNo) {
        OrderEntity order = new OrderEntity();
        order.setId(Math.abs(orderNo.hashCode()) + 1_000_000L);
        order.setOrderNo(orderNo);
        order.setBuyerId(2623900520L);
        order.setStoreId(2675237784L);
        order.setTotalOriginalAmount(1000L);
        order.setTotalActualAmount(1000L);
        order.setStatus("0");
        order.setDeliveryTemp("3201");
        order.setShippingFee(0L);
        order.setPaymentDeadline(LocalDateTime.now().plusDays(3));
        order.setPaymentAttempts(0);
        return order;
    }
}
