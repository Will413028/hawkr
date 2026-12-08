package io.github.will413028.hawkr.product.dto.response;

import io.github.will413028.hawkr.product.dto.request.CertificationDTO;
import io.github.will413028.hawkr.product.dto.request.ProductDescriptionDTO;
import io.github.will413028.hawkr.product.dto.request.ProductSkuDTO;
import io.github.will413028.hawkr.product.dto.request.ShippingMethodDTO;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.io.Serializable;
import java.math.BigDecimal;
import java.time.LocalDateTime;
import java.util.List;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ProductDetailDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String id;

    private String name;

    private BigDecimal rating;

    private Long salesCount;

    private Long stockQty;

    private Long favoriteCount;

    private Long reviewCount;

    private String status;

    private String publicationState;

    private Boolean purchasable;

    private Long categoryId;

    private String categoryName;

    private String origin;

    private ProductDescriptionDTO description;

    private List<GalleryItemDTO> gallery;

    private List<CertificationDTO> certifications;

    private Long priceMin;

    private Long priceMax;

    private Long listPriceMin;

    private Long listPriceMax;

    private Long salePriceMin;

    private Long salePriceMax;

    private List<String> deliveryTemp;

    private List<ShippingMethodDTO> shippingMethods;

    private List<ProductSkuDTO> skus;

    private LocalDateTime createdAt;

    private LocalDateTime updatedAt;

    private Long createdBy;

    private Long storeId;

    private Long version;

    private Long categoryLv3Id;

    private String categoryLv3Name;

    private Long categoryLv2Id;

    private String categoryLv2Name;

    private Long categoryLv1Id;

    private String categoryLv1Name;

    private SellerInfoDTO seller;

    private List<ReviewPreviewDTO> reviews;

    private List<HashtagItemDTO> hashtags;
}
