package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import io.github.will413028.hawkr.product.repository.StoreExposureRepository;
import org.springframework.stereotype.Service;

import java.util.List;

@Service
public class StoreExposureService {
    private static final ObsLogger log = ObsLogger.forClass(StoreExposureService.class);

    private final StoreExposureRepository storeExposureRepository;
    private final ProductRepository productRepository;
    private final ProductCacheService cacheService;
    private final ProductRevalidationService productRevalidationService;

    public StoreExposureService(StoreExposureRepository storeExposureRepository,
                                ProductRepository productRepository,
                                ProductCacheService cacheService,
                                ProductRevalidationService productRevalidationService) {
        this.storeExposureRepository = storeExposureRepository;
        this.productRepository = productRepository;
        this.cacheService = cacheService;
        this.productRevalidationService = productRevalidationService;
    }

    public boolean apply(long storeId, boolean exposable, long version) {
        int changed = storeExposureRepository.upsertIfNewer(storeId, exposable, version);
        if (changed == 0) {
            Long stored = storeExposureRepository.findVersion(storeId);
            if (stored == null || stored != version) {
                log.info("StoreExposure.stale",
                        "舊版本事件，未改動 storeId=" + storeId + " version=" + version + " stored=" + stored);
                return false;
            }
            log.info("StoreExposure.redelivered",
                    "同版本重送，重新清除快取 storeId=" + storeId + " version=" + version);
        }

        List<Long> productIds = productRepository.findProductIdsByStoreId(storeId);
        for (Long id : productIds) {
            cacheService.evictProductDetail(String.valueOf(id));
        }
        cacheService.evictProductListForWrite(storeId);
        if (!productIds.isEmpty()) {
            productRevalidationService.revalidateProductsWithSellers(productIds);
        }

        log.info("StoreExposure.applied",
                "店家可曝光狀態更新 storeId=" + storeId + " exposable=" + exposable
                        + " version=" + version + " products=" + productIds.size());
        return true;
    }
}
