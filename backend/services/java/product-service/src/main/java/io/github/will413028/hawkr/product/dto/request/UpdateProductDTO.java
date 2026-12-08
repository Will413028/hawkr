package io.github.will413028.hawkr.product.dto.request;

import lombok.Data;

import java.util.List;

@Data
public class UpdateProductDTO {
    private String idempotencyKey;

    private String productId;

    private Long storeId;

    private String name;

    private Long categoryId;

    private ProductDescriptionDTO description;

    private List<ProductImageDTO> images;

    private List<ProductSkuDTO> skus;

    private String origin;

    private List<CertificationDTO> certifications;

    private boolean updateCertifications;

    private String status;

    private List<String> hashtags;

    private boolean updateHashtags;

    private String expectedVersion;

    private boolean delegated;
}
