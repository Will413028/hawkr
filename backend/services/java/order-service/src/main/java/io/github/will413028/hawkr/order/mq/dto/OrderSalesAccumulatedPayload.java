package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.List;
import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record OrderSalesAccumulatedPayload(
        String eventId,
        String orderNo,
        String occurredAt,
        List<ProductSalesItem> items
) {
    public OrderSalesAccumulatedPayload(String orderNo, String occurredAt, List<ProductSalesItem> items) {
        this(UUID.randomUUID().toString(), orderNo, occurredAt, items);
    }

    @JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
    public record ProductSalesItem(
            UUID productId,
            Integer quantity
    ) {}
}
