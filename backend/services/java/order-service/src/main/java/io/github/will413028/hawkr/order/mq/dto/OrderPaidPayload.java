package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record OrderPaidPayload(
        String eventId,
        String orderNo,
        String shippingMethod,
        String occurredAt,
        Long buyerId,
        Long notifyBuyerAccountId,
        Long storeId,
        Long totalActualAmount,
        String sellerName,
        String sellerAvatarKey,
        String buyerNickname,
        String buyerAvatarKey,
        String correlationId,
        String invoiceSnapshotId
) {
    public OrderPaidPayload(
            String orderNo,
            String shippingMethod,
            String occurredAt,
            Long buyerId,
            Long notifyBuyerAccountId,
            Long storeId,
            Long totalActualAmount,
            String sellerName,
            String sellerAvatarKey,
            String buyerNickname,
            String buyerAvatarKey,
            String correlationId,
            String invoiceSnapshotId
    ) {
        this(UUID.randomUUID().toString(), orderNo, shippingMethod, occurredAt,
                buyerId, notifyBuyerAccountId, storeId, totalActualAmount,
                sellerName, sellerAvatarKey, buyerNickname, buyerAvatarKey,
                correlationId, invoiceSnapshotId);
    }
}
