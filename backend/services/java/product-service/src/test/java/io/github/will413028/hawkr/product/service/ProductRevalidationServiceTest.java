package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.cache.RevalidateClient;
import io.github.will413028.hawkr.product.entity.projection.ProductSellerRef;
import io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anySet;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
class ProductRevalidationServiceTest {
    @Mock RevalidateClient revalidateClient;
    @Mock ProductRepository productRepository;
    @Mock SellerGrpcClient sellerGrpcClient;

    ProductRevalidationService service;

    @BeforeEach
    void setUp() {
        service = new ProductRevalidationService(revalidateClient, productRepository, sellerGrpcClient);
    }

    private void stubStoreCodes(Long... storeIds) {
        Map<Long, SellerMeta> metas = new LinkedHashMap<>();
        for (Long id : storeIds) {
            metas.put(id, SellerMeta.newBuilder()
                    .setStoreId(String.valueOf(id))
                    .setStoreCode(String.valueOf(id + 900000000L))
                    .build());
        }
        when(sellerGrpcClient.batchGetSellerMetas(anySet())).thenReturn(metas);
    }

    @SuppressWarnings("unchecked")
    private List<String> captureTags() {
        ArgumentCaptor<List<String>> captor = ArgumentCaptor.forClass(List.class);
        verify(revalidateClient).bustAfterCommit(captor.capture());
        return captor.getValue();
    }

    @Test
    @DisplayName("欄位編輯：revalidateProduct 只含 product，不含 seller / home")
    void fieldEditEmitsProductOnly() {
        service.revalidateProduct(1001L);
        assertThat(captureTags()).containsExactly("product:1001");
    }

    @Test
    @DisplayName("庫存 / 改分類批次：revalidateProducts 只含每筆 product（去重），不反查賣家")
    void batchFieldEditEmitsProductsOnly() {
        service.revalidateProducts(List.of(1001L, 1002L, 1001L));

        assertThat(captureTags()).containsExactly("product:1001", "product:1002");
        verifyNoInteractions(productRepository);
    }

    @Test
    @DisplayName("空批次：不發任何 revalidate 請求")
    void emptyBatchIsNoop() {
        service.revalidateProducts(List.of());
        verifyNoInteractions(revalidateClient);
    }

    @Test
    @DisplayName("建立即上架 / 上下架跨 ACTIVE / 刪除前為 ACTIVE：revalidateProductAndSeller 含 product + seller")
    void productSetChangeEmitsProductAndSeller() {
        stubStoreCodes(2001L);
        service.revalidateProductAndSeller(1001L, 2001L);
        assertThat(captureTags())
                .containsExactlyInAnyOrder("product:1001", "seller:2001", "seller:900002001");
    }

    @Test
    @DisplayName("新建 DRAFT：revalidateSeller 只含 seller")
    void draftCreateEmitsSellerOnly() {
        stubStoreCodes(2001L);
        service.revalidateSeller(2001L);
        assertThat(captureTags()).containsExactlyInAnyOrder("seller:2001", "seller:900002001");
    }

    @Test
    @DisplayName("賣家批次下架：revalidateProductsWithSellers 含每筆 product + 反查去重後的 seller")
    void batchOffShelfEmitsProductsAndSellers() {
        when(productRepository.findProductSellerRefs(List.of(1001L, 1002L)))
                .thenReturn(List.of(new ProductSellerRef(1001L, 2001L), new ProductSellerRef(1002L, 2001L)));

        stubStoreCodes(2001L);

        service.revalidateProductsWithSellers(List.of(1001L, 1002L));

        assertThat(captureTags())
                .containsExactlyInAnyOrder(
                        "product:1001", "product:1002", "seller:2001", "seller:900002001");
    }

    @Test
    @DisplayName("賣家 tag 同時含 store_id（PDP）與 store_code（店面頁），兩者皆不可少")
    void sellerTagsCoverBothStorefrontAndPdpCacheKeys() {
        stubStoreCodes(2001L);

        service.revalidateSeller(2001L);

        assertThat(captureTags())
                .as("store_code 缺席 = 店面頁失效靜默打不中；store_id 缺席 = PDP 賣家卡片變舊")
                .contains("seller:900002001", "seller:2001");
    }

    @Test
    @DisplayName("seller-service 解析不到 store_code：fail-soft 退回只發 store_id，不整批放棄")
    void unresolvableStoreCodeDegradesToStoreIdOnly() {
        when(sellerGrpcClient.batchGetSellerMetas(anySet())).thenReturn(Map.of());

        service.revalidateProductAndSeller(1001L, 2001L);

        assertThat(captureTags()).containsExactlyInAnyOrder("product:1001", "seller:2001");
    }

    @Test
    @DisplayName("分類新增 / 還原：revalidateCategory 只含 category")
    void categoryCreateOrRestoreEmitsCategoryOnly() {
        service.revalidateCategory(9001L);
        assertThat(captureTags()).containsExactly("category:9001");
    }

    @Test
    @DisplayName("批次軟刪除：revalidateCategories 每筆 category 去重，單次 POST")
    void categoryBatchDeleteEmitsDistinctCategories() {
        service.revalidateCategories(List.of(9001L, 9002L, 9001L));

        assertThat(captureTags()).containsExactly("category:9001", "category:9002");
        verifyNoInteractions(productRepository);
    }

    @Test
    @DisplayName("空批次 / null 分類：不發任何 revalidate 請求")
    void emptyCategoryBatchIsNoop() {
        service.revalidateCategories(List.of());
        service.revalidateCategory(null);
        verifyNoInteractions(revalidateClient);
    }

    @Test
    @DisplayName("分類改名：category + 受影響 product 合成單次 POST，不共發 seller")
    void categoryRenameEmitsCategoryAndProductsInOnePost() {
        service.revalidateCategoryWithProducts(9001L, List.of(1001L, 1002L, 1001L));

        assertThat(captureTags())
                .containsExactly("category:9001", "product:1001", "product:1002");
        verify(revalidateClient, org.mockito.Mockito.times(1))
                .bustAfterCommit(org.mockito.ArgumentMatchers.anyList());
        verifyNoInteractions(sellerGrpcClient);
    }

    @Test
    @DisplayName("分類改名但底下無商品：只發 category，不發空的 product tag")
    void categoryRenameWithNoProductsEmitsCategoryOnly() {
        service.revalidateCategoryWithProducts(9001L, List.of());
        assertThat(captureTags()).containsExactly("category:9001");
    }

    @Test
    @DisplayName("分類變體不得直接發 domain-collection tag categories")
    void categoryVariantsNeverEmitDomainCollectionTag() {
        service.revalidateCategory(9001L);
        service.revalidateCategories(List.of(9002L));
        service.revalidateCategoryWithProducts(9003L, List.of(1001L));

        @SuppressWarnings("unchecked")
        ArgumentCaptor<List<String>> captor = ArgumentCaptor.forClass(List.class);
        verify(revalidateClient, org.mockito.Mockito.times(3)).bustAfterCommit(captor.capture());
        assertThat(captor.getAllValues())
                .allSatisfy(tags -> assertThat(tags).doesNotContain("categories", "home"));
    }

    @Test
    @DisplayName("所有變體都不再發 legacy home tag")
    void noVariantEmitsHomeTag() {
        when(productRepository.findProductSellerRefs(List.of(1001L)))
                .thenReturn(List.of(new ProductSellerRef(1001L, 2001L)));

        service.revalidateProduct(1001L);
        service.revalidateProducts(List.of(1001L));
        service.revalidateProductAndSeller(1001L, 2001L);
        service.revalidateSeller(2001L);
        service.revalidateProductsWithSellers(List.of(1001L));

        @SuppressWarnings("unchecked")
        ArgumentCaptor<List<String>> captor = ArgumentCaptor.forClass(List.class);
        verify(revalidateClient, org.mockito.Mockito.times(5)).bustAfterCommit(captor.capture());
        assertThat(captor.getAllValues()).allSatisfy(tags -> assertThat(tags).doesNotContain("home"));
    }
}
