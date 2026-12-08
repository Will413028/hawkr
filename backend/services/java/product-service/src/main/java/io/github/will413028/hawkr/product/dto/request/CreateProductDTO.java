package io.github.will413028.hawkr.product.dto.request;

import lombok.Data;

import java.util.List;

@Data
public class CreateProductDTO {
    private String idempotencyKey;

    private String name;

    private Long categoryId;

    private ProductDescriptionDTO description;

    private List<ProductImageDTO> images;

    private List<ProductSkuDTO> skus;

    private Long storeId;

    private String origin;

    private List<CertificationDTO> certifications;

    private String status;

    private List<String> hashtags;

    private boolean delegated;
}
