package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record PayoutCompletedPayload(
        String eventId,
        String orderNo,
        String storeId,
        String notifySellerAccountId,
        String payoutAmount,
        String tradeNo,
        String grantedAt
) {
    public PayoutCompletedPayload(String orderNo, String storeId, String notifySellerAccountId,
                                  String payoutAmount, String tradeNo, String grantedAt) {
        this(UUID.randomUUID().toString(), orderNo, storeId, notifySellerAccountId, payoutAmount,
                tradeNo, grantedAt);
    }
}
