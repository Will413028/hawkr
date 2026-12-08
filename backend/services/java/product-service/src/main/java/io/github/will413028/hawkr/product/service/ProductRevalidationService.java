package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.cache.RevalidateClient;
import io.github.will413028.hawkr.product.entity.projection.ProductSellerRef;
import io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import org.springframework.stereotype.Service;

import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;

@Service
public class ProductRevalidationService {
    private final RevalidateClient revalidateClient;
    private final ProductRepository productRepository;
    private final SellerGrpcClient sellerGrpcClient;

    public ProductRevalidationService(RevalidateClient revalidateClient,
                                      ProductRepository productRepository,
                                      SellerGrpcClient sellerGrpcClient) {
        this.revalidateClient = revalidateClient;
        this.productRepository = productRepository;
        this.sellerGrpcClient = sellerGrpcClient;
    }

    private Set<String> sellerTags(Set<Long> storeIds) {
        Set<String> tags = new LinkedHashSet<>();
        if (storeIds == null || storeIds.isEmpty()) return tags;
        for (Long id : storeIds) {
            if (id != null) tags.add("seller:" + id);
        }
        Map<Long, SellerMeta> metas = sellerGrpcClient.batchGetSellerMetas(storeIds);
        for (SellerMeta meta : metas.values()) {
            String storeCode = meta.getStoreCode();
            if (storeCode != null && !storeCode.isBlank()) {
                tags.add("seller:" + storeCode);
            }
        }
        return tags;
    }

    public void revalidateProduct(Long productId) {
        if (productId == null) return;
        revalidateClient.bustAfterCommit(List.of("product:" + productId));
    }

    public void revalidateProducts(Collection<Long> productIds) {
        List<String> tags = distinctProductTags(productIds);
        if (tags.isEmpty()) return;
        revalidateClient.bustAfterCommit(tags);
    }

    public void revalidateProductAndSeller(Long productId, Long sellerId) {
        Set<String> tags = new LinkedHashSet<>();
        if (productId != null) tags.add("product:" + productId);
        if (sellerId != null) tags.addAll(sellerTags(Set.of(sellerId)));
        if (!tags.isEmpty()) revalidateClient.bustAfterCommit(new ArrayList<>(tags));
    }

    public void revalidateSeller(Long sellerId) {
        if (sellerId == null) return;
        Set<String> tags = sellerTags(Set.of(sellerId));
        if (!tags.isEmpty()) revalidateClient.bustAfterCommit(new ArrayList<>(tags));
    }

    public void revalidateProductsWithSellers(Collection<Long> productIds) {
        if (productIds == null || productIds.isEmpty()) return;
        List<Long> ids = productIds.stream().filter(Objects::nonNull).distinct().toList();
        if (ids.isEmpty()) return;
        Set<String> tags = new LinkedHashSet<>();
        for (Long id : ids) tags.add("product:" + id);
        List<ProductSellerRef> refs = productRepository.findProductSellerRefs(ids);
        Set<Long> storeIds = new LinkedHashSet<>();
        for (ProductSellerRef r : refs) {
            if (r.sellerId() != null) storeIds.add(r.sellerId());
        }
        tags.addAll(sellerTags(storeIds));
        revalidateClient.bustAfterCommit(new ArrayList<>(tags));
    }

    public void revalidateCategory(Long categoryId) {
        if (categoryId == null) return;
        revalidateClient.bustAfterCommit(List.of("category:" + categoryId));
    }

    public void revalidateCategories(Collection<Long> categoryIds) {
        List<String> tags = distinctTags("category:", categoryIds);
        if (tags.isEmpty()) return;
        revalidateClient.bustAfterCommit(tags);
    }

    public void revalidateCategoryWithProducts(Long categoryId, Collection<Long> productIds) {
        Set<String> tags = new LinkedHashSet<>();
        if (categoryId != null) tags.add("category:" + categoryId);
        tags.addAll(distinctProductTags(productIds));
        if (!tags.isEmpty()) revalidateClient.bustAfterCommit(new ArrayList<>(tags));
    }

    private List<String> distinctTags(String prefix, Collection<Long> ids) {
        if (ids == null || ids.isEmpty()) return List.of();
        Set<String> tags = new LinkedHashSet<>();
        for (Long id : ids) {
            if (id != null) tags.add(prefix + id);
        }
        return new ArrayList<>(tags);
    }

    private List<String> distinctProductTags(Collection<Long> productIds) {
        return distinctTags("product:", productIds);
    }
}
