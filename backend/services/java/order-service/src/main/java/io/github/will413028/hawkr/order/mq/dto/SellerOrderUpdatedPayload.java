package io.github.will413028.hawkr.order.mq.dto;

import java.util.UUID;

public record SellerOrderUpdatedPayload(
        String eventId,
        Long sellerId,
        String orderNo,
        String source,
        String previousStatus,
        String status,
        String changedAt
) {
    public SellerOrderUpdatedPayload(
            Long sellerId,
            String orderNo,
            String source,
            String previousStatus,
            String status,
            String changedAt
    ) {
        this(UUID.randomUUID().toString(), sellerId, orderNo, source,
                previousStatus, status, changedAt);
    }
}
