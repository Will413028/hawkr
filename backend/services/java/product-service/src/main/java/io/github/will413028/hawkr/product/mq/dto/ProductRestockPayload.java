package io.github.will413028.hawkr.product.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record ProductRestockPayload(
        String eventId,
        String eventType,
        String productId,
        String productName,
        String imageKey,
        Long storeId,
        String occurredAt
) {}
