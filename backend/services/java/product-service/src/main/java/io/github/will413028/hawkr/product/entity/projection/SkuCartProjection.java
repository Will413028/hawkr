package io.github.will413028.hawkr.product.entity.projection;

import java.time.LocalDateTime;

public record SkuCartProjection(
        Long skuId,
        Long productId,
        Integer stockQty,
        Long price,
        Long salePrice,
        String shippingMethodJson,
        String productStatus,
        LocalDateTime productDeletedAt
) {}
