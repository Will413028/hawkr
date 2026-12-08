package io.github.will413028.hawkr.product.converter;

import io.github.will413028.hawkr.product.dto.request.ProductSkuDTO;
import io.github.will413028.hawkr.product.dto.request.UpdateProductDTO;
import io.github.will413028.hawkr.product.dto.response.ProductDetailDTO;
import io.github.will413028.hawkr.product.entity.ProductSkuEntity;
import io.github.will413028.hawkr.product.grpc.ProductDetail;
import io.github.will413028.hawkr.product.grpc.ProductSku;
import io.github.will413028.hawkr.product.grpc.UpdateProductRequest;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;

class ProductSkuVersionConversionTest {
    private final ProductProtoConverter protoConverter = new ProductProtoConverter();
    private final ProductSkuConverter skuConverter = new ProductSkuConverter();

    @Test
    @DisplayName("Entity.version → DTO.version：不下發，client 就沒有東西可以在下次寫回時回送")
    void entityVersionFlowsIntoDto() {
        ProductSkuEntity entity = new ProductSkuEntity();
        entity.setId(310L);
        entity.setSkuName("一箱");
        entity.setVersion(7L);

        assertEquals("7", skuConverter.toDTO(entity).getVersion());
    }

    @Test
    @DisplayName("Entity.version 為 null（migration 之前的舊物件）→ DTO 給 null，不得變成字面 \"null\"")
    void nullEntityVersionStaysNull() {
        ProductSkuEntity entity = new ProductSkuEntity();
        entity.setId(310L);
        entity.setSkuName("一箱");

        assertNull(skuConverter.toDTO(entity).getVersion());
    }

    @Test
    @DisplayName("DTO.version → proto version：Gateway 要靠它才有 skus[].version 可以吐給前端")
    void dtoVersionFlowsIntoProto() {
        ProductDetailDTO detail = new ProductDetailDTO();
        detail.setId("866542646616428481");
        detail.setSkus(List.of(ProductSkuDTO.builder().id("310").skuName("一箱").version("7").build()));

        ProductDetail proto = protoConverter.toProductDetailProto(detail);
        assertEquals(1, proto.getSkusCount(), "測試前提：只有一個 SKU");
        assertEquals("7", proto.getSkus(0).getVersion());
    }

    @Test
    @DisplayName("proto expected_version → DTO.expectedVersion：漏了的話 client 送了也到不了 CAS")
    void protoExpectedVersionFlowsIntoDto() {
        UpdateProductDTO dto = protoConverter.toUpdateDTO(requestWithSkuExpectedVersion("5"));
        assertEquals("5", onlySku(dto).getExpectedVersion());
    }

    @Test
    @DisplayName("proto expected_version 為空字串（舊 client）→ DTO 給 null，不得讓 parseLong 炸成 400")
    void emptyExpectedVersionBecomesNull() {
        UpdateProductDTO dto = protoConverter.toUpdateDTO(requestWithSkuExpectedVersion(""));
        assertNull(onlySku(dto).getExpectedVersion(),
                "空字串 = 沒帶 = 不比對；轉成空字串會讓 applySkuExpectedVersion 走進 parseLong");
    }

    private static UpdateProductRequest requestWithSkuExpectedVersion(String expectedVersion) {
        return UpdateProductRequest.newBuilder()
                .setProductId("866542646616428481")
                .setStoreId(2685914682L)
                .addSkus(ProductSku.newBuilder()
                        .setId("310")
                        .setSkuName("一箱")
                        .setUnit("3301")
                        .setPrice("500")
                        .setStockQty("30")
                        .setExpectedVersion(expectedVersion)
                        .build())
                .build();
    }

    private static ProductSkuDTO onlySku(UpdateProductDTO dto) {
        assertEquals(1, dto.getSkus().size(), "測試前提：只有一個 SKU");
        return dto.getSkus().get(0);
    }
}
