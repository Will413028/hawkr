package io.github.will413028.hawkr.aftersales.mq.payload;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record CancelCompletedPayload(
        String eventId,
        String orderNo,
        String cancelId,
        String occurredAt
) {
    public CancelCompletedPayload(String orderNo, String cancelId, String occurredAt) {
        this(UUID.randomUUID().toString(), orderNo, cancelId, occurredAt);
    }
}
