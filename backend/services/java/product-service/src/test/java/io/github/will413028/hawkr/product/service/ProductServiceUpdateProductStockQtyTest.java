package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.utils.code.ProductStatus;
import io.github.will413028.hawkr.product.converter.ProductEntityConverter;
import io.github.will413028.hawkr.product.converter.ProductSkuConverter;
import io.github.will413028.hawkr.product.dto.request.ProductSkuDTO;
import io.github.will413028.hawkr.product.dto.request.UpdateProductDTO;
import io.github.will413028.hawkr.product.dto.response.ProductDetailDTO;
import io.github.will413028.hawkr.product.entity.ProductEntity;
import io.github.will413028.hawkr.product.entity.ProductSkuEntity;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import io.github.will413028.hawkr.product.repository.ProductSkuRepository;
import io.github.will413028.hawkr.product.service.helper.ProductMediaReferenceLinker;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyBoolean;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class ProductServiceUpdateProductStockQtyTest {
    @Mock ProductRepository productRepository;
    @Mock io.github.will413028.hawkr.product.repository.StoreExposureRepository storeExposureRepository;
    @Mock ProductSkuRepository productSkuRepository;
    @Mock ProductEntityConverter productEntityConverter;
    @Mock ProductSkuConverter productSkuConverter;
    @Mock IdempotencyService idempotencyService;
    @Mock ProductCacheService cacheService;
    @Mock CategoryService categoryService;
    @Mock HashtagService hashtagService;
    @Mock ProductRevalidationService productRevalidationService;
    @Mock ProductMediaReferenceLinker mediaReferenceLinker;
    @Mock ProductCertificationApplicationService certificationApplicationService;
    @InjectMocks ProductService productService;

    private static final long PID = 1001L;
    private static final long STORE = 2685914682L;
    private static final int STOCK_IN_DB = 30;
    private static final int STOCK_IN_REQUEST = 7;

    private final List<Long> stockSeenByUpdate = new ArrayList<>();

    private ProductEntity persistedProduct() {
        ProductEntity e = new ProductEntity();
        e.setId(PID);
        e.setStoreId(STORE);
        e.setStatus(ProductStatus.INACTIVE.value());
        e.setName("有機小松菜");
        e.setCategoryLv1(11L);
        e.setCategoryLv2(12L);
        e.setCategory(13L);
        e.setStockQty((long) STOCK_IN_DB);
        e.setVersion(3L);
        return e;
    }

    private ProductSkuEntity persistedSku() {
        ProductSkuEntity s = new ProductSkuEntity();
        s.setId(101L);
        s.setProductId(PID);
        s.setSkuName("300g");
        s.setPrice(100L);
        s.setStockQty(STOCK_IN_DB);
        s.setVersion(5L);
        return s;
    }

    private void wireHappyPath() {
        when(productRepository.findByIdAndStoreId(PID, STORE))
                .thenReturn(Optional.of(persistedProduct()));
        when(productSkuRepository.findByProductId(PID))
                .thenReturn(new ArrayList<>(List.of(persistedSku())));
        when(productSkuRepository.updateById(any())).thenReturn(1);
        when(productEntityConverter.toDetailDTO(any(), any(), anyBoolean())).thenReturn(new ProductDetailDTO());
        when(categoryService.getCategoryNames(any()))
                .thenReturn(new java.util.HashMap<>(java.util.Map.of(11L, "蔬菜", 12L, "葉菜", 13L, "小松菜")));
        when(productRepository.updateById(any())).thenAnswer(inv -> {
            stockSeenByUpdate.add(((ProductEntity) inv.getArgument(0)).getStockQty());
            return 1;
        });
        org.mockito.Mockito.doAnswer(inv -> {
            ProductSkuEntity target = inv.getArgument(0);
            ProductSkuDTO source = inv.getArgument(1);
            if (source.getStockQty() != null) {
                target.setStockQty(source.getStockQty());
            }
            return null;
        }).when(productSkuConverter).updateEntity(any(), any());
    }

    private UpdateProductDTO dto(List<ProductSkuDTO> skus) {
        UpdateProductDTO dto = new UpdateProductDTO();
        dto.setIdempotencyKey("idem-" + System.nanoTime());
        dto.setProductId(String.valueOf(PID));
        dto.setStoreId(STORE);
        dto.setName("有機小松菜（改名）");
        dto.setSkus(skus);
        return dto;
    }

    private ProductSkuDTO requestSku() {
        return ProductSkuDTO.builder()
                .id("101")
                .skuName("300g")
                .price(100L)
                .stockQty(STOCK_IN_REQUEST)
                .weight(BigDecimal.ONE)
                .lengthCm(BigDecimal.ONE)
                .widthCm(BigDecimal.ONE)
                .heightCm(BigDecimal.ONE)
                .build();
    }

    @Test
    @DisplayName("純商品編輯（未帶 skus）→ stock_qty 不得進 UPDATE，否則會蓋掉編輯期間的庫存異動")
    void productOnlyEditDoesNotWriteStockQty() {
        wireHappyPath();

        productService.updateProduct(dto(null));

        assertEquals(1, stockSeenByUpdate.size(), "應該只有一次 product updateById");
        assertNull(stockSeenByUpdate.get(0),
                "未帶 skus 的請求根本不打算改庫存，卻把交易開頭讀到的 SKU 快照加總寫了回去。"
                        + "庫存異動走 reaggregateStockFromSku 且刻意不 bump product.version"
                        + "（F41 第 11 列）⇒ 本次的 version CAS 對那筆異動完全失明、照樣 rows=1 ⇒ "
                        + "異動被靜默覆寫。stockQty 沒有 @TableField，設成 null 才會被 MyBatis-Plus "
                        + "預設的 NOT_NULL 策略排除出 UPDATE");
    }

    @Test
    @DisplayName("純商品編輯的回應仍要帶既有庫存（不得因為不寫 DB 就把回應裡的 stock 變成 null）")
    void productOnlyEditStillReportsStockInResponse() {
        wireHappyPath();

        productService.updateProduct(dto(null));

        org.mockito.ArgumentCaptor<ProductEntity> forDto =
                org.mockito.ArgumentCaptor.forClass(ProductEntity.class);
        org.mockito.Mockito.verify(productEntityConverter).toDetailDTO(forDto.capture(), any(), anyBoolean());
        assertEquals((long) STOCK_IN_DB, forDto.getValue().getStockQty(),
                "回應用的 entity 在 updateById 之後必須把加總補回來");
    }

    @Test
    @DisplayName("有帶 skus → stock_qty 照常寫入（本次修改不得把 SKU 編輯路徑的庫存維護一起關掉）")
    void skuEditStillWritesAggregatedStockQty() {
        wireHappyPath();

        productService.updateProduct(dto(List.of(requestSku())));

        assertEquals(1, stockSeenByUpdate.size(), "應該只有一次 product updateById");
        assertEquals((long) STOCK_IN_REQUEST, stockSeenByUpdate.get(0),
                "賣家確實送了 SKU（且已逐筆過 #2545 的 SKU 層 CAS），加總是本次意圖的一部分，必須落盤；"
                        + "寫成 " + STOCK_IN_DB + " 表示讀到的是 DB 快照而非請求值，寫成 null 表示整條 "
                        + "cascade 被關掉");
    }
}
