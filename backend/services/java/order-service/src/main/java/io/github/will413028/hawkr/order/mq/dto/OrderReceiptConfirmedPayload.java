package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record OrderReceiptConfirmedPayload(
        String eventId,
        String orderNo,
        String confirmType
) {
    public OrderReceiptConfirmedPayload(String orderNo, String confirmType) {
        this(UUID.randomUUID().toString(), orderNo, confirmType);
    }
}
