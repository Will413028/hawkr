package io.github.will413028.hawkr.product.dto.request;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.math.BigDecimal;
import java.util.List;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ProductSkuDTO {
    private String id;

    private String skuName;

    private BigDecimal weight;

    private String unit;

    private Long price;

    private Long salePrice;

    private Integer stockQty;

    private BigDecimal lengthCm;

    private BigDecimal widthCm;

    private BigDecimal heightCm;

    private List<ShippingMethodDTO> shippingMethods;

    private String version;

    private String expectedVersion;
}
