package io.github.will413028.hawkr.product.entity.projection;

import java.time.LocalDateTime;

public record RestockTransitionProjection(
        Long productId,
        Long stockQty,
        String status,
        String name,
        String primaryObjectKey,
        Long storeId,
        LocalDateTime deletedAt
) {}
