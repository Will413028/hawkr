package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.entity.projection.ProductSellerRef;
import io.github.will413028.hawkr.product.repository.FavoriteCountEventDedupRepository;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

@Service
public class FavoriteCountService {
    private static final ObsLogger log = ObsLogger.forClass(FavoriteCountService.class);

    private final FavoriteCountEventDedupRepository dedupRepository;
    private final ProductRepository productRepository;
    private final ProductCacheService cacheService;

    public FavoriteCountService(FavoriteCountEventDedupRepository dedupRepository,
                                ProductRepository productRepository,
                                ProductCacheService cacheService) {
        this.dedupRepository = dedupRepository;
        this.productRepository = productRepository;
        this.cacheService = cacheService;
    }

    @Transactional
    public boolean applyCountUpdate(String eventId, String eventType, Long productId, int delta) {
        int dedupAffected = dedupRepository.insertIfAbsent(eventId, eventType, productId);
        if (dedupAffected == 0) {
            log.info("FavoriteCountService.duplicate",
                    "重複事件，跳過 eventId=" + eventId + " productId=" + productId);
            return false;
        }
        int updated = productRepository.incrementFavoriteCount(productId, delta);
        if (updated == 0) {
            log.warn("FavoriteCountService.noop",
                    "商品不存在 / 已軟刪除 / favorite_count 已為 0 productId="
                            + productId + " delta=" + delta);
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
