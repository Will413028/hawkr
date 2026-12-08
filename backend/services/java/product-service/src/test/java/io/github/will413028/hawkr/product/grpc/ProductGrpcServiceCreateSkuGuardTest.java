package io.github.will413028.hawkr.product.grpc;

import io.github.will413028.hawkr.common.grpc.DelegationCapability;
import io.github.will413028.hawkr.common.grpc.DelegationContext;
import io.github.will413028.hawkr.common.grpc.GrpcAuthContext;
import io.github.will413028.hawkr.common.utils.code.AccountType;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.product.converter.ProductProtoConverter;
import io.github.will413028.hawkr.product.dto.request.CreateProductDTO;
import io.github.will413028.hawkr.product.dto.response.ProductDetailDTO;
import io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.product.repository.ProductSkuRepository;
import io.github.will413028.hawkr.product.service.ProductService;
import io.grpc.Context;
import io.grpc.stub.StreamObserver;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class ProductGrpcServiceCreateSkuGuardTest {
    private static final long STORE_ID = 2685914682L;

    @Mock private ProductService productService;
    @Mock private ProductProtoConverter protoConverter;
    @Mock private io.github.will413028.hawkr.product.service.ProductCacheService cacheService;
    @Mock private io.github.will413028.hawkr.product.service.CategoryCacheService categoryCacheService;
    @Mock private org.springframework.data.redis.core.StringRedisTemplate redisTemplate;
    @Mock private io.github.will413028.hawkr.product.service.StockService stockService;
    @Mock private SellerGrpcClient sellerGrpcClient;
    @Mock private ProductSkuRepository skuRepository;
    @Mock private io.github.will413028.hawkr.product.service.GovCertificationService govCertificationService;
    @Mock private io.github.will413028.hawkr.product.service.HashtagService hashtagService;
    @Mock private io.github.will413028.hawkr.product.service.PopularHashtagService popularHashtagService;
    @Mock private io.github.will413028.hawkr.product.repository.ProductRepository productRepository;
    @Mock io.github.will413028.hawkr.product.service.ProductCertificationApplicationService certificationApplicationService;
    @Mock io.github.will413028.hawkr.product.converter.ProductCertificationApplicationConverter certificationConverter;

    private Context previousContext;

    @BeforeEach
    void attachSellerContext() {
        previousContext = Context.current()
                .withValue(GrpcAuthContext.ACCOUNT_ID, STORE_ID)
                .withValue(GrpcAuthContext.ACCOUNT_TYPE, AccountType.SELLER.value())
                .attach();

        ProductDetailDTO created = ProductDetailDTO.builder().id("7495464541774413824").name("蓮霧").build();
        when(protoConverter.toCreateDTO(any())).thenReturn(new CreateProductDTO());
        when(productService.createProductWithWarnings(any()))
                .thenReturn(io.github.will413028.hawkr.product.dto.response.ProductWriteOutcome.of(created, java.util.List.of()));
        when(protoConverter.toProductDetailProto(created)).thenReturn(ProductDetail.newBuilder().build());
    }

    @AfterEach
    void detachSellerContext() {
        Context.current().detach(previousContext);
    }

    private ProductGrpcService buildService() {
        return new ProductGrpcService(
                productService, protoConverter, cacheService, categoryCacheService,
                redisTemplate, stockService, sellerGrpcClient,
                skuRepository, govCertificationService, hashtagService, popularHashtagService,
                productRepository,
                certificationApplicationService, certificationConverter);
    }

    private static CreateProductRequest.Builder validRequestWithoutSkus() {
        return CreateProductRequest.newBuilder()
                .setStoreId(STORE_ID)
                .setIdempotencyKey("idem-2701445588392001")
                .setName("蓮霧");
    }

    private static ProductSku aSku() {
        return ProductSku.newBuilder()
                .setSkuName("大顆裝 1kg")
                .setPrice("300")
                .setStockQty("10")
                .build();
    }

    private CreateProductResponse call(CreateProductRequest request) {
        @SuppressWarnings("unchecked")
        StreamObserver<CreateProductResponse> observer = mock(StreamObserver.class);
        buildService().createProduct(request, observer);

        ArgumentCaptor<CreateProductResponse> captor = ArgumentCaptor.forClass(CreateProductResponse.class);
        verify(observer).onNext(captor.capture());
        verify(observer).onCompleted();
        return captor.getValue();
    }

    @Test
    @DisplayName("零 SKU → INVALID_PARAM，且商品絕不能已經被建出來")
    void zeroSkusIsRejectedBeforeAnyWrite() {
        CreateProductResponse response = call(validRequestWithoutSkus().build());

        verify(productService, never()).createProductWithWarnings(any());

        assertEquals(GrpcResponseCode.INVALID_PARAM.code(), response.getCode());
        assertTrue(response.getMessage().contains("SKU"),
                "訊息要指出是 SKU 這一條，否則賣家看到的是無從下手的「參數錯誤」");
    }

    @Test
    @DisplayName("代行路徑走同一個守衛（收斂點不是只擋賣家本人）")
    void zeroSkusIsRejectedOnDelegatedPathToo() {
        CreateProductResponse response = call(validRequestWithoutSkus()
                .setDelegation(DelegationContext.newBuilder()
                        .setSessionId("2701445588392001")
                        .setOperatorAdminId("42")
                        .setCapability(DelegationCapability.PRODUCTS_WRITE)
                        .setAuditLogId("7495464541774413824")
                        .build())
                .build());

        verify(productService, never()).createProductWithWarnings(any());
        assertEquals(GrpcResponseCode.INVALID_PARAM.code(), response.getCode());
    }

    @Test
    @DisplayName("控制組：帶一個 SKU 時確實建得成（證明上面兩測不是被別的必填檢查擋掉）")
    void oneSkuPassesTheGuard() {
        CreateProductResponse response = call(validRequestWithoutSkus().addSkus(aSku()).build());

        assertEquals(GrpcResponseCode.SUCCESS.code(), response.getCode());
        verify(productService).createProductWithWarnings(any());
    }
}
