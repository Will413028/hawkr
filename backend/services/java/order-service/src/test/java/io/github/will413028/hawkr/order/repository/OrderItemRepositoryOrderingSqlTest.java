package io.github.will413028.hawkr.order.repository;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class OrderItemRepositoryOrderingSqlTest {
    @Test
    @DisplayName("findByOrderNo 與 findFirstByOrderNo 的排序鍵逐字一致")
    void firstItemMeansTheSameThingInBothQueries() {
        String all = MapperSql.orderByOf(
                MapperSql.select(OrderItemRepository.class, "findByOrderNo", String.class));
        String first = MapperSql.orderByOf(
                MapperSql.select(OrderItemRepository.class, "findFirstByOrderNo", String.class));

        assertThat(all)
                .as("findByOrderNo 沒有 ORDER BY ⇒ 它的 items[0] 與 findFirstByOrderNo 隨時可能是不同商品")
                .isNotNull();
        assertThat(first)
                .as("findFirstByOrderNo 沒有 ORDER BY ⇒ 這個錨失效了，不是通過")
                .isNotNull();
        assertThat(all)
                .as("兩支查詢都在回答「第一件是哪一件」，排序鍵分岔＝同一筆訂單在兩個畫面上的第一件不同")
                .isEqualTo(first);
    }
}
