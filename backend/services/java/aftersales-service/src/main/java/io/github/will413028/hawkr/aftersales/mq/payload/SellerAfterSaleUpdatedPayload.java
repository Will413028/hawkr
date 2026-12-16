package io.github.will413028.hawkr.aftersales.mq.payload;

import java.util.UUID;

public record SellerAfterSaleUpdatedPayload(
        String eventId,
        Long sellerId,
        String orderNo,
        String afterSaleCaseNo,
        String source,
        String status,
        String changedAt
) {
    public SellerAfterSaleUpdatedPayload(
            Long sellerId,
            String orderNo,
            String afterSaleCaseNo,
            String source,
            String status,
            String changedAt
    ) {
        this(UUID.randomUUID().toString(), sellerId, orderNo, afterSaleCaseNo, source, status, changedAt);
    }
}
