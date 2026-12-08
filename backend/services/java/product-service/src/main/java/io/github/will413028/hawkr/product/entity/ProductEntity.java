package io.github.will413028.hawkr.product.entity;

import com.baomidou.mybatisplus.annotation.*;
import io.github.will413028.hawkr.product.config.typehandler.CertificationListTypeHandler;
import io.github.will413028.hawkr.product.config.typehandler.GalleryListTypeHandler;
import io.github.will413028.hawkr.product.config.typehandler.ProductDescriptionTypeHandler;
import io.github.will413028.hawkr.product.config.typehandler.ShippingMethodItemListTypeHandler;
import lombok.Data;

import java.io.Serializable;
import java.math.BigDecimal;
import java.time.LocalDateTime;
import java.util.List;
import java.util.Map;

@Data
@TableName(value = "product", autoResultMap = true)
public class ProductEntity implements Serializable {
    private static final long serialVersionUID = 1L;

    @TableId(type = IdType.INPUT)
    private Long id;

    private String name;

    private BigDecimal rating;

    private String status;

    private LocalDateTime firstPublishedAt;

    private Long category;

    private Long categoryLv2;

    private Long categoryLv1;

    private String catL1Name;

    private String catL2Name;

    private String catL3Name;

    private String origin;

    @TableField(typeHandler = ProductDescriptionTypeHandler.class)
    private ProductDescription description;

    private String pureDescription;

    private String searchableText;

    @TableField(typeHandler = GalleryListTypeHandler.class)
    private List<GalleryItem> gallery;

    @TableField(typeHandler = CertificationListTypeHandler.class)
    private List<CertificationItem> certifications;

    @TableField(updateStrategy = FieldStrategy.IGNORED)
    private Long priceMin;

    @TableField(updateStrategy = FieldStrategy.IGNORED)
    private Long priceMax;

    @TableField(updateStrategy = FieldStrategy.IGNORED)
    private Long listPriceMin;

    @TableField(updateStrategy = FieldStrategy.IGNORED)
    private Long listPriceMax;

    @TableField(updateStrategy = FieldStrategy.IGNORED)
    private Long salePriceMin;

    @TableField(updateStrategy = FieldStrategy.IGNORED)
    private Long salePriceMax;

    @TableField(updateStrategy = FieldStrategy.NEVER)
    private Long salesCount;

    private Long stockQty;

    @TableField(updateStrategy = FieldStrategy.NEVER)
    private Long favoriteCount;

    @TableField(updateStrategy = FieldStrategy.NEVER)
    private Long reviewCount;

    @TableField(typeHandler = ShippingMethodItemListTypeHandler.class)
    private List<ProductSkuEntity.ShippingMethodItem> shippingMethods;

    @Version
    private Long version;

    @TableField(fill = FieldFill.INSERT, updateStrategy = FieldStrategy.NEVER)
    private LocalDateTime createdAt;

    private Long createdBy;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;

    private Long updatedBy;

    private LocalDateTime deletedAt;

    @TableField(updateStrategy = FieldStrategy.NEVER)
    private LocalDateTime sellerDeletedAt;

    @TableField(value = "store_id", updateStrategy = FieldStrategy.NEVER)
    private Long storeId;

    @Data
    public static class GalleryItem implements Serializable {
        private static final long serialVersionUID = 1L;
        private String assetId;
        private String objectKey;
    }

    @Data
    public static class CertificationItem implements Serializable {
        private static final long serialVersionUID = 1L;
        private String name;
        private String certNo;
    }

    @Data
    public static class ProductDescription implements Serializable {
        private static final long serialVersionUID = 1L;
        private String version;
        private List<DescriptionBlock> blocks;
    }

    @Data
    public static class DescriptionBlock implements Serializable {
        private static final long serialVersionUID = 1L;
        private String type;
        private String id;

        private String content;
        private Map<String, Object> style;

        private String stagedToken;
        private String assetId;
        private String objectKey;
        private Integer width;
        private Integer height;
        private String alt;

        private java.util.List<InlineRun> runs;
        private String tableJson;
        private String listJson;
    }

    @Data
    @com.fasterxml.jackson.annotation.JsonInclude(com.fasterxml.jackson.annotation.JsonInclude.Include.NON_NULL)
    public static class InlineRun implements Serializable {
        private static final long serialVersionUID = 1L;
        private String text;
        private Boolean bold;
        private Boolean italic;
        private Boolean underline;
        private String color;
        private String href;
    }
}
