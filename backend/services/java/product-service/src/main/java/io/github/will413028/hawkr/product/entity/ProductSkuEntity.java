package io.github.will413028.hawkr.product.entity;

import com.baomidou.mybatisplus.annotation.*;
import io.github.will413028.hawkr.product.config.typehandler.RestrictedCategoryCodeListTypeHandler;
import io.github.will413028.hawkr.product.config.typehandler.ShippingMethodItemListTypeHandler;
import lombok.Data;

import java.io.Serializable;
import java.math.BigDecimal;
import java.time.LocalDateTime;
import java.util.List;

@Data
@TableName(value = "product_sku", autoResultMap = true)

public class ProductSkuEntity implements Serializable {
    private static final long serialVersionUID = 1L;

    @TableId(type = IdType.AUTO)
    private Long id;

    private Long productId;

    private String skuName;

    private BigDecimal weight;

    private String unit;

    private Long price;

    @TableField(updateStrategy = FieldStrategy.IGNORED)
    private Long salePrice;

    private Integer stockQty;

    private BigDecimal lengthCm;

    private BigDecimal widthCm;

    private BigDecimal heightCm;

    @TableField(typeHandler = ShippingMethodItemListTypeHandler.class)
    private List<ShippingMethodItem> shippingMethod;

    @TableField(typeHandler = RestrictedCategoryCodeListTypeHandler.class)
    private List<String> restrictedCategoryCodes;

    @Version
    private Long version;

    @TableField(fill = FieldFill.INSERT, updateStrategy = FieldStrategy.NEVER)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;

    @Data
    public static class ShippingMethodItem implements Serializable {
        private static final long serialVersionUID = 1L;
        private String type;
        private String temperature;
        private String freeThreshold;
        private String feePayer;
    }
}
