package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record OrderDeliveredPayload(
        String eventId,
        String orderNo,
        String buyerId,
        String notifyBuyerAccountId,
        String autoCompleteAt
) {
    public OrderDeliveredPayload(
            String orderNo,
            String buyerId,
            String notifyBuyerAccountId,
            String autoCompleteAt
    ) {
        this(UUID.randomUUID().toString(), orderNo, buyerId, notifyBuyerAccountId, autoCompleteAt);
    }
}
