package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import org.springframework.context.annotation.Lazy;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

@Service
public class ProductCascadeService {
    private static final ObsLogger log = ObsLogger.forClass(ProductCascadeService.class);

    private final ProductService productService;
    private final ProductRepository productRepository;

    public ProductCascadeService(
            @Lazy ProductService productService,
            ProductRepository productRepository) {
        this.productService = productService;
        this.productRepository = productRepository;
    }

    public List<Long> findProductIdsByCategoryLevel(Long categoryId, int level) {
        if (categoryId == null || level < 1 || level > 3) return List.of();
        return productRepository.findIdsByCategoryLevel(categoryId, level);
    }

    @Transactional(propagation = Propagation.REQUIRED)
    public int reflow(List<Long> productIds, String taskType) {
        if (productIds == null || productIds.isEmpty()) return 0;
        int updated = productService.reflowSearchableForProductIds(productIds);
        log.info("cascadeReflow", "task=" + taskType + ", affected=" + productIds.size() + ", updated=" + updated);
        return updated;
    }
}
