package io.github.will413028.hawkr.product.dto.response;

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
public class ProductListItemDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String id;

    private String name;

    private BigDecimal rating;

    private String status;

    private Long categoryId;

    private String categoryName;

    private String origin;

    private List<GalleryItemDTO> gallery;

    private Long priceMin;

    private Long priceMax;

    private Long listPriceMin;

    private Long listPriceMax;

    private Long salePriceMin;

    private Long salePriceMax;

    private LocalDateTime createdAt;

    private Integer reviewCount;

    private Long storeId;

    private Long version;

    private Long salesCount;

    private SellerInfoDTO seller;

    private List<String> skuNames;

    private List<HashtagItemDTO> hashtags;

    private List<String> deliveryTemp;

    private List<io.github.will413028.hawkr.product.dto.request.CertificationDTO> certifications;

    private Long stockQty;

    private Long favoriteCount;

    private List<io.github.will413028.hawkr.product.entity.ProductSkuEntity.ShippingMethodItem> shippingMethods;
}
