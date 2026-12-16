package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.List;
import java.util.UUID;

@JsonIgnoreProperties(ignoreUnknown = true)
@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record OrderCancelledPayload(
        String eventId,
        String orderNo,
        String stockTxId,
        List<StockItemPayload> items,
        String occurredAt,
        Long buyerId,
        Long notifyBuyerAccountId,
        Long storeId,
        Long notifySellerAccountId,
        String sellerName,
        String sellerAvatarKey,
        String cancelReason
) {
    public OrderCancelledPayload(
            String orderNo,
            String stockTxId,
            List<StockItemPayload> items,
            String occurredAt,
            Long buyerId,
            Long notifyBuyerAccountId,
            Long storeId,
            Long notifySellerAccountId,
            String sellerName,
            String sellerAvatarKey,
            String cancelReason
    ) {
        this(UUID.randomUUID().toString(), orderNo, stockTxId, items, occurredAt,
                buyerId, notifyBuyerAccountId, storeId, notifySellerAccountId, sellerName,
                sellerAvatarKey, cancelReason);
    }

    @JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
    public record StockItemPayload(UUID skuId, String quantity) {}
}
