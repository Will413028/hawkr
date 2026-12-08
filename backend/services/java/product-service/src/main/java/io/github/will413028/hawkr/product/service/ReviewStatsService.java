package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.entity.projection.ProductSellerRef;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import org.springframework.stereotype.Service;

import java.math.BigDecimal;
import java.util.List;

@Service
public class ReviewStatsService {
    private static final ObsLogger log = ObsLogger.forClass(ReviewStatsService.class);

    private final ProductRepository productRepository;
    private final ProductCacheService cacheService;

    public ReviewStatsService(ProductRepository productRepository, ProductCacheService cacheService) {
        this.productRepository = productRepository;
        this.cacheService = cacheService;
    }

    public boolean applyReviewStats(Long productId, BigDecimal avgRating, long reviewCount) {
        BigDecimal effectiveRating = reviewCount > 0 ? avgRating : null;
        int updated = productRepository.updateReviewStats(productId, effectiveRating, reviewCount);
        if (updated == 0) {
            log.warn("ReviewStatsService.noop",
                    "商品不存在 / 已軟刪除 productId=" + productId
                            + " rating=" + avgRating + " reviewCount=" + reviewCount);
            return false;
        }
        cacheService.evictProductDetail(productId.toString());
        Long ownerId = productRepository.findProductSellerRefs(List.of(productId)).stream()
                .findFirst().map(ProductSellerRef::sellerId).orElse(null);
        if (ownerId != null) {
            cacheService.evictProductListForWrite(ownerId);
        }
        return true;
    }
}
