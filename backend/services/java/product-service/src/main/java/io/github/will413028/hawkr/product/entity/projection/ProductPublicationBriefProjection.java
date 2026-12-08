package io.github.will413028.hawkr.product.entity.projection;

import java.time.LocalDateTime;

public record ProductPublicationBriefProjection(
        Long id,
        String name,
        String status,
        LocalDateTime firstPublishedAt,
        LocalDateTime deletedAt,
        LocalDateTime sellerDeletedAt,
        boolean storeExposable) {}
