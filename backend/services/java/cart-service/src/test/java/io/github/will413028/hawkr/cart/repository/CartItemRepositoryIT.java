package io.github.will413028.hawkr.cart.repository;

import io.github.will413028.hawkr.cart.entity.CartItemEntity;
import io.github.will413028.hawkr.common.config.MyBatisPlusAutoConfiguration;
import org.flywaydb.core.Flyway;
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
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;

import java.util.List;

import static org.junit.jupiter.api.Assertions.*;

@Testcontainers
@SpringBootTest(classes = CartItemRepositoryIT.TestBoot.class)
@Tag("integration")
class CartItemRepositoryIT {
    @Container
    static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine")
            .withDatabaseName("cart_test")
            .withUsername("test")
            .withPassword("test");

    @DynamicPropertySource
    static void registerProps(DynamicPropertyRegistry registry) {
        registry.add("spring.datasource.url", POSTGRES::getJdbcUrl);
        registry.add("spring.datasource.username", POSTGRES::getUsername);
        registry.add("spring.datasource.password", POSTGRES::getPassword);
        registry.add("spring.datasource.driver-class-name", () -> "org.postgresql.Driver");
        registry.add("hawkr.db.bootstrap.enabled", () -> "false");
        registry.add("spring.flyway.enabled", () -> "false");
        registry.add("hawkr.tsid.enabled", () -> "false");
        registry.add("grpc.server.port", () -> "-1");
        registry.add("spring.cloud.nacos.discovery.enabled", () -> "false");
        registry.add("spring.cloud.discovery.enabled", () -> "false");
        registry.add("spring.cloud.service-registry.auto-registration.enabled", () -> "false");
    }

    @BeforeAll
    static void runFlywayMigration() {
        Flyway.configure()
                .dataSource(POSTGRES.getJdbcUrl(), POSTGRES.getUsername(), POSTGRES.getPassword())
                .locations("classpath:db/migration")
                .load()
                .migrate();
    }

    @SpringBootConfiguration
    @EnableAutoConfiguration
    @Import(MyBatisPlusAutoConfiguration.class)
    @MapperScan("io.github.will413028.hawkr.cart.repository")
    static class TestBoot {}

    @Autowired private CartItemRepository repository;
    @Autowired private JdbcTemplate jdbc;

    @BeforeEach
    void cleanCartItems() {
        jdbc.execute("TRUNCATE TABLE cart_items RESTART IDENTITY CASCADE");
    }

    @Test
    @DisplayName("deleteSelfOwnedGuestItems: deletes only rows matching guestId + one of the given storeIds + NORMAL status")
    void deleteSelfOwnedGuestItems_deletesOnlyMatchingRows() {
        insertCartItem(1001L, "guest-A", 9001L, "0");
        insertCartItem(1002L, "guest-A", 9002L, "0");
        insertCartItem(1003L, "guest-A", 7777L, "0");
        insertCartItem(1004L, "guest-A", 9001L, "1");
        insertCartItem(1005L, "guest-B", 9001L, "0");

        int affected = repository.deleteSelfOwnedGuestItems("guest-A", List.of(9001L, 9002L));

        assertEquals(2, affected);
        assertEquals(0, countById(1001L), "item 1001 (self-owned store 9001, NORMAL) should be deleted");
        assertEquals(0, countById(1002L), "item 1002 (self-owned store 9002, NORMAL) should be deleted");
        assertEquals(1, countById(1003L), "item 1003 (different store) must survive");
        assertEquals(1, countById(1004L), "item 1004 (LOCKED) must survive");
        assertEquals(1, countById(1005L), "item 1005 (different guestId) must survive");
        assertEquals(3, jdbc.queryForObject("SELECT COUNT(*) FROM cart_items", Integer.class),
                "items 1003/1004/1005 must survive");
    }

    @Test
    @DisplayName("deleteSelfOwnedGuestItems: empty storeIds list is a no-op, never sends a malformed empty IN ()")
    void deleteSelfOwnedGuestItems_emptyStoreIds_isNoOp() {
        insertCartItem(2001L, "guest-A", 9001L, "0");

        int affected = repository.deleteSelfOwnedGuestItems("guest-A", List.of());

        assertEquals(0, affected);
        assertEquals(1, jdbc.queryForObject("SELECT COUNT(*) FROM cart_items", Integer.class));
    }

    @Test
    @DisplayName("UUID sku_id / product_id: entity insert and select round-trip through the mapper")
    void uuidIdsRoundTripThroughMapper() {
        java.util.UUID skuId = new java.util.UUID(3L, 1L);
        java.util.UUID productId = new java.util.UUID(4L, 1L);
        CartItemEntity entity = new CartItemEntity();
        entity.setId(3001L);
        entity.setGuestId("guest-U");
        entity.setStoreId(9001L);
        entity.setSkuId(skuId);
        entity.setProductId(productId);
        entity.setQuantity(1);
        entity.setAddedUnitPrice(100L);
        entity.setAddedListPrice(100L);
        entity.setMaxLimitSnapshot(10);
        entity.setSkuNameSnapshot("test sku");
        entity.setStatus("0");

        repository.insert(entity);

        CartItemEntity read = repository.findByGuestIdAndSkuId("guest-U", skuId);
        assertNotNull(read);
        assertEquals(skuId, read.getSkuId());
        assertEquals(productId, read.getProductId());
    }

    @Test
    @DisplayName("UUID sku_id: <foreach> over List<UUID> expands and matches in lock / unlock / remove")
    void uuidForeachLockUnlockRemove() {
        java.util.UUID sku1 = new java.util.UUID(5L, 1L);
        java.util.UUID sku2 = new java.util.UUID(5L, 2L);
        java.util.UUID sku3 = new java.util.UUID(5L, 3L);
        insertBuyerItem(4001L, 55L, sku1);
        insertBuyerItem(4002L, 55L, sku2);
        insertBuyerItem(4003L, 55L, sku3);

        int locked = repository.lockItemsByBuyerAndSkus(55L, "CK1",
                java.time.LocalDateTime.now().plusMinutes(10), List.of(sku1, sku2));
        assertEquals(2, locked);

        int unlocked = repository.unlockItemsByCheckoutId(55L, "CK1", List.of(sku1));
        assertEquals(1, unlocked);

        int removed = repository.removeByCheckoutId(55L, "CK1", List.of(sku2));
        assertEquals(1, removed);
        assertEquals(0, countById(4002L));
        assertEquals(1, countById(4001L));
        assertEquals(1, countById(4003L));
    }

    private void insertBuyerItem(long id, long buyerId, java.util.UUID skuId) {
        jdbc.update("""
                INSERT INTO cart_items
                    (id, buyer_id, store_id, sku_id, product_id, quantity,
                     added_unit_price, added_list_price, max_limit_snapshot, sku_name_snapshot, status)
                VALUES (?, ?, 9001, ?, ?, 1, 100, 100, 10, 'test sku', '0')
                """, id, buyerId, skuId, new java.util.UUID(6L, id));
    }

    private void insertCartItem(long id, String guestId, long storeId, String status) {
        jdbc.update("""
                INSERT INTO cart_items
                    (id, guest_id, store_id, sku_id, product_id, quantity,
                     added_unit_price, added_list_price, max_limit_snapshot, sku_name_snapshot, status)
                VALUES (?, ?, ?, ?, ?, 1, 100, 100, 10, 'test sku', ?)
                """,
                id, guestId, storeId, new java.util.UUID(1L, id), new java.util.UUID(2L, id), status);
    }

    private int countById(long id) {
        Integer count = jdbc.queryForObject("SELECT COUNT(*) FROM cart_items WHERE id = ?", Integer.class, id);
        return count == null ? 0 : count;
    }
}
