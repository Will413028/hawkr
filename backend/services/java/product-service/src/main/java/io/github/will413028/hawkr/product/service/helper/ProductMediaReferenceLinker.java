package io.github.will413028.hawkr.product.service.helper;

import io.github.will413028.hawkr.common.utils.code.AssetReferenceType;
import io.github.will413028.hawkr.product.entity.ProductEntity;
import io.github.will413028.hawkr.product.grpc.client.MediaGrpcClient;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
import java.util.List;

@Component
@RequiredArgsConstructor
public class ProductMediaReferenceLinker {
    private final MediaGrpcClient mediaGrpcClient;

    public List<String> collectGalleryAssetIds(List<ProductEntity.GalleryItem> gallery) {
        if (gallery == null || gallery.isEmpty()) {
            return new ArrayList<>();
        }
        List<String> ids = new ArrayList<>();
        for (ProductEntity.GalleryItem item : gallery) {
            if (item != null && item.getAssetId() != null && !item.getAssetId().isEmpty()) {
                ids.add(item.getAssetId());
            }
        }
        return ids;
    }

    public List<String> collectDescriptionAssetIds(ProductEntity.ProductDescription description) {
        if (description == null || description.getBlocks() == null) {
            return new ArrayList<>();
        }
        List<String> ids = new ArrayList<>();
        for (ProductEntity.DescriptionBlock block : description.getBlocks()) {
            if (block != null && "image".equals(block.getType())
                    && block.getAssetId() != null && !block.getAssetId().isEmpty()) {
                ids.add(block.getAssetId());
            }
        }
        return ids;
    }

    public void linkGallery(Long productId, List<ProductEntity.GalleryItem> gallery) {
        List<String> assetIds = collectGalleryAssetIds(gallery);
        if (assetIds.isEmpty()) {
            return;
        }
        mediaGrpcClient.linkImages(assetIds, AssetReferenceType.PRODUCT.value(), productId.toString());
    }

    public void linkDescription(Long productId, ProductEntity.ProductDescription description) {
        List<String> assetIds = collectDescriptionAssetIds(description);
        if (assetIds.isEmpty()) {
            return;
        }
        mediaGrpcClient.linkImages(assetIds, AssetReferenceType.PRODUCT_DESC.value(), productId.toString());
    }
}
