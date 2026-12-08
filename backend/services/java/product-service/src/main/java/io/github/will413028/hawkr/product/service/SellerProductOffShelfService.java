package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.ProductStatus;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

@Service
public class SellerProductOffShelfService {
    private static final ObsLogger log = ObsLogger.forClass(SellerProductOffShelfService.class);

    private final ProductRepository productRepository;
    private final ProductCacheService cacheService;
    private final ProductRevalidationService productRevalidationService;

    public SellerProductOffShelfService(ProductRepository productRepository,
                                        ProductCacheService cacheService,
                                        ProductRevalidationService productRevalidationService) {
        this.productRepository = productRepository;
        this.cacheService = cacheService;
        this.productRevalidationService = productRevalidationService;
    }

    @Transactional
    public int offShelfAllByMerchant(Long storeId) {
        String active = ProductStatus.ACTIVE.value();
        String inactive = ProductStatus.INACTIVE.value();

        productRepository.stampSellerDeletedByMerchant(storeId);

        List<Long> ids = productRepository.findProductIdsBySellerAndStatus(storeId, active);
        if (ids.isEmpty()) {
            cacheService.evictProductListForWrite(storeId);
            log.info("SellerProductOffShelf.noop",
                    "無 ACTIVE 商品可下架 storeId=" + storeId);
            return 0;
        }

        productRepository.batchUpdateStatusByIds(ids, inactive, storeId);

        for (Long id : ids) {
            cacheService.evictProductDetail(String.valueOf(id));
        }

        cacheService.evictProductListForWrite(storeId);

        productRevalidationService.revalidateProductsWithSellers(ids);

        log.info("SellerProductOffShelf.done",
                "賣家刪除批次下架 storeId=" + storeId + " count=" + ids.size());
        return ids.size();
    }
}
