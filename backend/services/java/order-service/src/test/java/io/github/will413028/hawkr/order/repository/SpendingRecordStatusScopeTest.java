package io.github.will413028.hawkr.order.repository;

import io.github.will413028.hawkr.common.utils.code.OrderStatus;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.Mockito.CALLS_REAL_METHODS;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.withSettings;

class SpendingRecordStatusScopeTest {
    private static final List<String> EXPECTED =
            List.of(OrderStatus.COMPLETED.value(), OrderStatus.PARTIALLY_REFUNDED.value());

    private static OrderRepository realDefaults() {
        return mock(OrderRepository.class, withSettings().defaultAnswer(CALLS_REAL_METHODS));
    }

    @Test
    @DisplayName("消費紀錄明細納入 COMPLETED(50) 與 PARTIALLY_REFUNDED(60)")
    void findBuyerOrdersForSeller_usesCompletedAndPartiallyRefunded() {
        OrderRepository repo = realDefaults();

        repo.findBuyerOrdersForSeller(1001L, 2001L, 20, 0);

        @SuppressWarnings("unchecked")
        ArgumentCaptor<List<String>> captor = ArgumentCaptor.forClass(List.class);
        verify(repo).findBuyerOrdersForSellerByStatuses(
                anyLong(), anyLong(), captor.capture(), anyInt(), anyInt());
        assertEquals(EXPECTED, captor.getValue());
    }

    @Test
    @DisplayName("筆數查詢與明細用同一組狀態（否則分頁 total 與 records 對不上）")
    void countBuyerOrdersForSeller_sameStatusesAsList() {
        OrderRepository repo = realDefaults();

        repo.countBuyerOrdersForSeller(1001L, 2001L);

        @SuppressWarnings("unchecked")
        ArgumentCaptor<List<String>> captor = ArgumentCaptor.forClass(List.class);
        verify(repo).countBuyerOrdersForSellerByStatuses(anyLong(), anyLong(), captor.capture());
        assertEquals(EXPECTED, captor.getValue());
    }

    @Test
    @DisplayName("會員卡彙總與明細用同一組狀態（否則逐列相加 ≠ 總額）")
    void findBuyerMerchantSummary_sameStatusesAsList() {
        OrderRepository repo = realDefaults();

        repo.findBuyerMerchantSummary(1001L);

        @SuppressWarnings("unchecked")
        ArgumentCaptor<List<String>> captor = ArgumentCaptor.forClass(List.class);
        verify(repo).findBuyerMerchantSummaryByStatuses(anyLong(), captor.capture());
        assertEquals(EXPECTED, captor.getValue());
    }

    @Test
    @DisplayName("FULLY_REFUNDED(70) / CANCELLED(80) 不納入消費紀錄")
    void spendingRecordStatuses_excludeFullyRefundedAndCancelled() {
        OrderRepository repo = realDefaults();
        repo.findBuyerOrdersForSeller(1001L, 2001L, 20, 0);

        @SuppressWarnings("unchecked")
        ArgumentCaptor<List<String>> captor = ArgumentCaptor.forClass(List.class);
        verify(repo).findBuyerOrdersForSellerByStatuses(
                anyLong(), anyLong(), captor.capture(), anyInt(), anyInt());
        List<String> statuses = captor.getValue();

        assertFalse(statuses.contains(OrderStatus.FULLY_REFUNDED.value()),
                "70 的 refund_total_amount 未被維護，納入會顯示錯誤的「退回 0」");
        assertFalse(statuses.contains(OrderStatus.CANCELLED.value()),
                "80 從未成交，不是消費紀錄");
        assertTrue(statuses.contains(OrderStatus.PARTIALLY_REFUNDED.value()),
                "60 是「已完成訂單事後退部分款」，漏掉它就是本次要修的 bug");
    }

    @Test
    @DisplayName("三支查詢都走 statuses 集合，不再寫死單一狀態")
    void allThreeQueriesTakeStatusList() {
        OrderRepository repo = realDefaults();

        repo.findBuyerOrdersForSeller(1L, 2L, 1, 0);
        repo.countBuyerOrdersForSeller(1L, 2L);
        repo.findBuyerMerchantSummary(1L);

        verify(repo).findBuyerOrdersForSellerByStatuses(anyLong(), anyLong(), anyList(), anyInt(), anyInt());
        verify(repo).countBuyerOrdersForSellerByStatuses(anyLong(), anyLong(), anyList());
        verify(repo).findBuyerMerchantSummaryByStatuses(anyLong(), anyList());
    }
}
