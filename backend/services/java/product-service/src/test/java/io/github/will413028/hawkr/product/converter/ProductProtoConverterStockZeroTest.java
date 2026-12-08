package io.github.will413028.hawkr.product.converter;

import io.github.will413028.hawkr.product.dto.request.ProductSkuDTO;
import io.github.will413028.hawkr.product.dto.request.UpdateProductDTO;
import io.github.will413028.hawkr.product.grpc.ProductSku;
import io.github.will413028.hawkr.product.grpc.UpdateProductRequest;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;

class ProductProtoConverterStockZeroTest {
    private final ProductProtoConverter converter = new ProductProtoConverter();

    private static UpdateProductRequest requestWithSkuStock(String stockQty) {
        return UpdateProductRequest.newBuilder()
                .setProductId("866542646616428481")
                .setStoreId(2685914682L)
                .addSkus(ProductSku.newBuilder()
                        .setId("310")
                        .setSkuName("一箱")
                        .setUnit("3301")
                        .setPrice("500")
                        .setStockQty(stockQty)
                        .build())
                .build();
    }

    private static ProductSkuDTO onlySku(UpdateProductDTO dto) {
        assertEquals(1, dto.getSkus().size(), "測試前提：只有一個 SKU");
        return dto.getSkus().get(0);
    }

    @Test
    @DisplayName("stockQty=\"0\" → DTO 給 0（售完真的送得下去），不是 null")
    void zeroStockSurvivesConversion() {
        ProductSkuDTO sku = onlySku(converter.toUpdateDTO(requestWithSkuStock("0")));
        assertEquals(
                0,
                sku.getStockQty(),
                "0 被轉成 null 的話，updateEntity 會跳過 ⇒ 賣家無法把 SKU 設為售完");
    }

    @Test
    @DisplayName("stockQty=\"\"（未提供）→ null，維持 partial-update 語意")
    void absentStockStaysNull() {
        assertNull(onlySku(converter.toUpdateDTO(requestWithSkuStock(""))).getStockQty());
    }

    @Test
    @DisplayName("一般正值照常轉換")
    void positiveStockConverts() {
        assertEquals(30, onlySku(converter.toUpdateDTO(requestWithSkuStock("30"))).getStockQty());
    }

    @Test
    @DisplayName("非數字字串 → null，不拋例外（沿用 parseIntOrNull 既有約定）")
    void garbageStockBecomesNull() {
        assertNull(onlySku(converter.toUpdateDTO(requestWithSkuStock("abc"))).getStockQty());
    }
}
