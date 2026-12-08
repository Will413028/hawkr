package io.github.will413028.hawkr.product.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record ProductCertificationVerifyRequestedPayload(
        String eventId,
        String eventType,
        String applicationId,
        String productId,
        String storeId,
        String certificationType,
        String certificateNo,
        boolean requiresManualReview,
        String occurredAt
) {}
