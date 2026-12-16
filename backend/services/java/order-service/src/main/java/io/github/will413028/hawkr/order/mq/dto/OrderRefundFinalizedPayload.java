package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record OrderRefundFinalizedPayload(
        String eventId,
        String orderNo,
        String occurredAt,
        String storeId,
        String buyerId,
        String refundRef,
        String refundSource,
        String refundOutcome,
        String refundAmount,
        String orderTotalActualAmount,
        String cumulativeRefundAmount,
        String caseNo,
        String cancelId,
        String paymentMethod,
        String refundedAt,
        String correlationId
) {
    public OrderRefundFinalizedPayload(
            String orderNo,
            String occurredAt,
            String storeId,
            String buyerId,
            String refundRef,
            String refundSource,
            String refundOutcome,
            String refundAmount,
            String orderTotalActualAmount,
            String cumulativeRefundAmount,
            String caseNo,
            String cancelId,
            String paymentMethod,
            String refundedAt,
            String correlationId
    ) {
        this(UUID.randomUUID().toString(), orderNo, occurredAt, storeId, buyerId,
                refundRef, refundSource, refundOutcome, refundAmount,
                orderTotalActualAmount, cumulativeRefundAmount,
                caseNo, cancelId, paymentMethod, refundedAt, correlationId);
    }
}
