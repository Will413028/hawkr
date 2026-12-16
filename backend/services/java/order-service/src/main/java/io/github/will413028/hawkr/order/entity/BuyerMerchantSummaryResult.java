package io.github.will413028.hawkr.order.entity;

import java.math.BigDecimal;
import java.time.LocalDateTime;

public class BuyerMerchantSummaryResult {
    private long storeId;
    private BigDecimal totalSpending;
    private LocalDateTime lastOrderTime;
    private BigDecimal totalRefund;

    public long getStoreId() { return storeId; }
    public void setStoreId(long storeId) { this.storeId = storeId; }

    public BigDecimal getTotalSpending() { return totalSpending; }
    public void setTotalSpending(BigDecimal totalSpending) { this.totalSpending = totalSpending; }

    public LocalDateTime getLastOrderTime() { return lastOrderTime; }
    public void setLastOrderTime(LocalDateTime lastOrderTime) { this.lastOrderTime = lastOrderTime; }

    public BigDecimal getTotalRefund() { return totalRefund; }
    public void setTotalRefund(BigDecimal totalRefund) { this.totalRefund = totalRefund; }
}
