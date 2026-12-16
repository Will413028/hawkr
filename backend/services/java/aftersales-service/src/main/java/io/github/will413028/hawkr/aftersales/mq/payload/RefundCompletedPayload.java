package io.github.will413028.hawkr.aftersales.mq.payload;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import com.fasterxml.jackson.databind.annotation.JsonNaming;

import java.util.UUID;

@JsonNaming(PropertyNamingStrategies.SnakeCaseStrategy.class)
public record RefundCompletedPayload(
        String eventId,
        String caseNo,
        String orderNo,
        String refundOutcome,
        String refundAmount,
        String paymentMethod,
        String externalRefId,
        String occurredAt,
        String actor,
        String sellerAccountId,
        String storeId,
        String buyerId,
        String notifyBuyerAccountId
) {
    public RefundCompletedPayload(
            String caseNo,
            String orderNo,
            String refundOutcome,
            String refundAmount,
            String paymentMethod,
            String externalRefId,
            String occurredAt,
            String actor,
            String sellerAccountId,
            String storeId,
            String buyerId,
            String notifyBuyerAccountId
    ) {
        this(UUID.randomUUID().toString(), caseNo, orderNo, refundOutcome,
                refundAmount, paymentMethod, externalRefId, occurredAt,
                actor, sellerAccountId, storeId, buyerId, notifyBuyerAccountId);
    }
}
