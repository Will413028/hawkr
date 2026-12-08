package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record OrderCompletedPayload(
        String eventId,
        String orderNo,
        String buyerId,
        String notifyBuyerAccountId,
        String storeId,
        String notifySellerAccountId,
        String totalActualAmount,
        String confirmType,
        String completedAt
) {
    public OrderCompletedPayload(
            String orderNo,
            String buyerId,
            String notifyBuyerAccountId,
            String storeId,
            String notifySellerAccountId,
            String totalActualAmount,
            String confirmType,
            String completedAt
    ) {
        this(UUID.randomUUID().toString(), orderNo, buyerId, notifyBuyerAccountId,
                storeId, notifySellerAccountId, totalActualAmount, confirmType, completedAt);
    }
}
