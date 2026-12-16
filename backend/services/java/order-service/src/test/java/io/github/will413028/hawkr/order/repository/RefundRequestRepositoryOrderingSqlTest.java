package io.github.will413028.hawkr.order.repository;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class RefundRequestRepositoryOrderingSqlTest {
    @Test
    @DisplayName("findByOrderNo 以 created_at 為首鍵（時間軸的順序要真的是時間）")
    void refundHistoryIsOrderedByTimeNotByPrimaryKey() {
        String orderBy = MapperSql.orderByOf(
                MapperSql.select(RefundRequestRepository.class, "findByOrderNo", String.class));

        assertThat(orderBy)
                .as("findByOrderNo 沒有 ORDER BY ⇒ 這個錨失效了，不是通過")
                .isNotNull();
        assertThat(orderBy)
                .as("退款歷程的首鍵不是 created_at ⇒ request_no 非本服務產生，"
                        + "字典序不等於時序，時間軸會排出與時間無關的順序")
                .containsPattern("^(\\w+\\.)?created_at(?![_a-zA-Z])");
    }
}
