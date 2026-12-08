package io.github.will413028.hawkr.product.converter;

import io.github.will413028.hawkr.product.dto.request.UpdateProductDTO;
import io.github.will413028.hawkr.product.grpc.Certification;
import io.github.will413028.hawkr.product.grpc.UpdateProductRequest;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.junit.jupiter.MockitoExtension;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

@ExtendWith(MockitoExtension.class)
class ProductProtoConverterCertificationClearTest {
    private final ProductProtoConverter converter = new ProductProtoConverter();

    private static UpdateProductRequest.Builder base() {
        return UpdateProductRequest.newBuilder()
                .setProductId("866542646616428481")
                .setStoreId(2685914682L);
    }

    @Test
    @DisplayName("update_certifications=true ＋ 空清單 → DTO 給空 list（可清空），不是 null")
    void clearsWhenFlagSetAndListEmpty() {
        UpdateProductDTO dto = converter.toUpdateDTO(
                base().setUpdateCertifications(true).build());

        assertNotNull(dto.getCertifications(),
                "null 會讓 ProductEntityConverter 整段跳過 ⇒ 認證清不掉");
        assertTrue(dto.getCertifications().isEmpty());
    }

    @Test
    @DisplayName("未帶旗標 ＋ 空清單 → 維持 null（不動認證），這是舊 client 的相容行為")
    void keepsCurrentWhenNoFlagAndListEmpty() {
        UpdateProductDTO dto = converter.toUpdateDTO(base().build());

        assertNull(dto.getCertifications(),
                "沒有任何一方表達要動認證時就不該動它");
    }

    @Test
    @DisplayName("未帶旗標 ＋ 非空清單 → 仍然更新（product-service 與 gateway 分開部署的窗口）")
    void stillUpdatesWhenNoFlagButListNonEmpty() {
        UpdateProductDTO dto = converter.toUpdateDTO(
                base().addCertifications(
                        Certification.newBuilder()
                                .setName("3701")
                                .setCertNo("1-1-0987654321")
                                .build())
                        .build());

        assertNotNull(dto.getCertifications(),
                "少了這個相容分支，先上的那個服務會讓認證更新在部署窗口內全部失效");
        assertEquals(1, dto.getCertifications().size());
        assertEquals("3701", dto.getCertifications().get(0).getName());
    }

    @Test
    @DisplayName("旗標 ＋ 非空清單 → 全量取代")
    void replacesWhenFlagSetAndListNonEmpty() {
        UpdateProductDTO dto = converter.toUpdateDTO(
                base().setUpdateCertifications(true)
                        .addCertifications(
                                Certification.newBuilder()
                                        .setName("3702")
                                        .setCertNo("A-2-1234567890")
                                        .build())
                        .build());

        assertEquals(1, dto.getCertifications().size());
        assertEquals("3702", dto.getCertifications().get(0).getName());
        assertEquals("A-2-1234567890", dto.getCertifications().get(0).getCertNo());
    }
}
