package io.github.will413028.hawkr.product.mq.dto;

import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

@JsonInclude(JsonInclude.Include.NON_NULL)
@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record ProductCertificationDecidedPayload(
        String eventId,
        String eventType,
        String applicationId,
        String productId,
        String productName,
        String storeId,
        String sellerAccountId,
        String certificationType,
        String certificateNo,
        String decidedBy,
        String reasonCode,
        String publicReason,
        String occurredAt
) {
    public static final String DECIDED_BY_SYSTEM = "SYSTEM";
    public static final String DECIDED_BY_ADMIN = "ADMIN";
}
