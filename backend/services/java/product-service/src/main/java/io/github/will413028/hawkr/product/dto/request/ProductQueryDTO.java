package io.github.will413028.hawkr.product.dto.request;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ProductQueryDTO {
    private java.util.List<Long> categoryIds;

    private String keyword;

    private Integer page;

    private Integer pageSize;

    private String sort;

    private String status;

    private Long ownerStoreId;

    private Long storeId;

    private boolean publicApi;

    private java.util.List<String> hashtags;

    private boolean hashtagMatchAll;

    private java.util.List<String> deliveryTempFilter;

    private java.util.List<String> certificationTypes;

    private Long priceMinFilter;

    private Long priceMaxFilter;

    private java.util.List<Long> storeIds;

    private String sellerCityCode;

    private boolean followedProductOnly;

    private boolean followedSellerOnly;

    private Long viewerBuyerId;

    private java.util.List<Long> followedProductIds;

    public int getEffectivePage() {
        return page != null && page > 0 ? page : 1;
    }

    public int getEffectivePageSize() {
        if (pageSize == null || pageSize <= 0) {
            return 20;
        }
        return Math.min(pageSize, 100);
    }

    public int getOffset() {
        return (getEffectivePage() - 1) * getEffectivePageSize();
    }
}
