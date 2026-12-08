package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.order.TestIds;
import io.github.will413028.hawkr.common.utils.code.ShippingTemperature;
import io.github.will413028.hawkr.order.checkout.CheckoutValidator.ValidationResult;
import io.github.will413028.hawkr.order.checkout.client.CheckoutCouponGrpcClient;
import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.coupon.grpc.CouponValidateResult;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.grpc.CheckoutConfirmRequest;
import io.github.will413028.hawkr.order.grpc.CheckoutPreviewData;
import io.github.will413028.hawkr.order.grpc.CheckoutItem;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.InvoiceGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.ProductGrpcClient;
import io.github.will413028.hawkr.order.repository.OrderOutboxMapper;
import io.github.will413028.hawkr.order.mq.OrderEventPublisher;
import io.github.will413028.hawkr.order.repository.AutoRefundTaskRepository;
import io.github.will413028.hawkr.order.repository.CartCleanupRetryTaskRepository;
import io.github.will413028.hawkr.order.repository.FinancialLogRepository;
import io.github.will413028.hawkr.order.repository.OrderInvoiceSnapshotRepository;
import io.github.will413028.hawkr.order.repository.OrderItemRepository;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.order.repository.RefundRequestRepository;
import io.github.will413028.hawkr.order.repository.StockTxRecordRepository;
import io.github.will413028.hawkr.order.service.OrderCompletionTxHandler;
import io.github.will413028.hawkr.order.service.OrderCreationTxHandler;
import io.github.will413028.hawkr.order.service.OrderService;
import io.github.will413028.hawkr.order.service.OrderNoGenerator;
import io.github.will413028.hawkr.invoice.grpc.ValidateOrderInvoiceInputInternalResponse;
import io.github.will413028.hawkr.product.grpc.BatchGetProductForCheckoutResponse;
import io.github.will413028.hawkr.product.grpc.ProductForCheckoutInfo;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import io.github.will413028.hawkr.order.grpc.client.CartGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.AfterSalesGrpcClient;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;

import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class OrderPolicySnapshotChainContractTest {
    private static final long STORE_ID = 2685914682L;
    private static final long BUYER_ID = 2623900520L;
    private static final String SKU_ID = TestIds.id(5001L).toString();
    private static final String CHECKOUT_ID = "CHK-POLICY-CHAIN";
    private static final String TEMP = ShippingTemperature.CHILLED.value();

    @Mock private ProductGrpcClient productGrpcClient;
    @Mock private SellerGrpcClient sellerGrpcClient;
    @Mock private InvoiceGrpcClient invoiceGrpcClient;
    @Mock private BuyerGrpcClient buyerGrpcClient;
    @Mock private CheckoutCouponGrpcClient couponGrpcClient;
    @Mock private SellerGrpcClient orderServiceSellerClient;
    @Mock private CheckoutValidator checkoutValidator;
    @Mock private StringRedisTemplate redisTemplate;
    @Mock private ValueOperations<String, String> valueOperations;
    @Mock private OrderRepository orderRepository;

    private OrderService orderService;
    private OrderCreationTxHandler txHandler;
    private CheckoutService service;

    @BeforeAll
    static void initTsid() {
        try {
            io.github.will413028.hawkr.common.utils.TsidUtil.init(300, 0);
        } catch (Exception ignored) {
        }
    }

    @BeforeEach
    void setUp() {
        when(productGrpcClient.batchGetProductForCheckout(anyList()))
                .thenReturn(BatchGetProductForCheckoutResponse.newBuilder()
                        .putData(SKU_ID, ProductForCheckoutInfo.newBuilder()
                                .setProductId(TestIds.id(9001L).toString())
                                .setSkuName("大")
                                .setProductName("蘋果禮盒")
                                .setStoreId(String.valueOf(STORE_ID))
                                .setListPrice("500")
                                .setStockQty("10")
                                .setIsActive(true)
                                .build())
                        .build());
        when(sellerGrpcClient.resolvePrincipals(anyList()))
                .thenReturn(PrincipalResolution.allResolved(Map.of(STORE_ID, STORE_ID)));
        when(buyerGrpcClient.resolvePrincipals(anyList()))
                .thenReturn(PrincipalResolution.allResolved(Map.of(BUYER_ID, BUYER_ID)));
        when(sellerGrpcClient.getSellerMeta(anyLong())).thenReturn(SellerMeta.newBuilder()
                .setSellerName("測試賣家")
                .setCanAcceptOrders(true)
                .build());
        when(checkoutValidator.validate(anyList()))
                .thenReturn(new ValidationResult(true, java.util.Set.of(TEMP), List.of()));
        when(redisTemplate.opsForValue()).thenReturn(valueOperations);

        when(invoiceGrpcClient.validateOrderInvoiceInput(any()))
                .thenReturn(ValidateOrderInvoiceInputInternalResponse.newBuilder().setCode(0).build());

        OrderConfig orderConfig = mock(OrderConfig.class);
        when(orderConfig.getPaymentDeadlineSeconds()).thenReturn(259200L);
        OrderNoGenerator orderNoGenerator = mock(OrderNoGenerator.class);
        when(orderNoGenerator.generateOrderNo()).thenReturn("O20260910001");
        txHandler = new OrderCreationTxHandler(
                orderRepository, mock(OrderItemRepository.class), mock(StockTxRecordRepository.class),
                mock(OrderInvoiceSnapshotRepository.class), orderNoGenerator, orderConfig);
        orderService = new OrderService(
                orderRepository, mock(OrderItemRepository.class), mock(RefundRequestRepository.class),
                mock(FinancialLogRepository.class), mock(StockTxRecordRepository.class),
                mock(CartCleanupRetryTaskRepository.class), mock(AutoRefundTaskRepository.class),
                orderNoGenerator, stockDeductingProductClient(), mock(CartGrpcClient.class),
                orderConfig, mock(OrderEventPublisher.class), orderServiceSellerClient,
                mock(BuyerGrpcClient.class), mock(AfterSalesGrpcClient.class),
                mock(OrderCompletionTxHandler.class), txHandler, mock(OrderOutboxMapper.class),
                new OrderPolicyResolver(),
                mock(io.github.will413028.hawkr.order.service.CouponReleaseService.class),
                new io.micrometer.core.instrument.simple.SimpleMeterRegistry());

        service = new CheckoutService(productGrpcClient, sellerGrpcClient, buyerGrpcClient,
                couponGrpcClient, invoiceGrpcClient, checkoutValidator, orderService,
                new OrderPolicyResolver(), redisTemplate, null, null);
    }

    @Test
    @DisplayName("preview → Redis 快照 → confirm → 建單：政策五欄一路到 INSERT 的 entity 上")
    void policySurvivesTheWholeChainFromPreviewToInsert() {
        OrderEntity inserted = confirmAndCaptureInsertedOrder();

        assertThat(inserted.getCommerceModel())
                .as("commerce_model 掉棒 ⇒ INSERT 省略該欄 ⇒ 吃 DB DEFAULT").isEqualTo("SELLER_DIRECT");
        assertThat(inserted.getCollectionModel())
                .as("collection_model 掉棒 ⇒ 收款主體判定失去權威來源").isEqualTo("SELLER_MERCHANT");
        assertThat(inserted.getFulfillmentMode())
                .as("賣家自寄；fulfillment_mode 掉棒會吃 DB DEFAULT").isEqualTo("SELLER_MANAGED");
        assertThat(inserted.getInvoiceModel()).isEqualTo("SELLER_TO_BUYER");
        assertThat(inserted.getPolicyVersion())
                .as("policy_version 掉棒 ⇒ 新單與 DB DEFAULT 的 v0-legacy 無法區分").isEqualTo("v1-foundation");
    }

    @Test
    @DisplayName("preview 與 confirm 的運費固定 0：總額 = 商品小計 − 折扣，落庫的 shipping_fee 也是 0")
    void checkoutShippingFeeIsAlwaysZero() {
        when(couponGrpcClient.validateCoupon(anyString(), anyLong(), anyLong(), anyLong()))
                .thenReturn(CouponValidateResult.newBuilder().setValid(true).setDiscountAmount("100").build());

        io.github.will413028.hawkr.order.grpc.CheckoutPreviewData preview = service.preview(
                List.of(CheckoutItem.newBuilder().setSkuId(SKU_ID).setProductId(TestIds.id(9001L).toString()).setQuantity("2").build()),
                TEMP, "TPL-1", BUYER_ID, false);
        assertThat(preview.getTotalShippingFee()).isEqualTo("0");
        assertThat(preview.getOrderGroups(0).getShippingFee()).isEqualTo("0");
        assertThat(preview.getTotalOriginalAmount()).isEqualTo("1000");
        assertThat(preview.getTotalDiscount()).isEqualTo("100");
        assertThat(preview.getTotalActualAmount()).isEqualTo("900");

        ArgumentCaptor<String> stored = ArgumentCaptor.forClass(String.class);
        verify(valueOperations).set(anyString(), stored.capture(), any(java.time.Duration.class));
        when(valueOperations.getAndDelete(anyString())).thenReturn(stored.getValue());
        when(couponGrpcClient.reserveCoupon(anyString(), anyLong(), anyString(), anyLong(), anyLong()))
                .thenReturn("INSTANCE-1");
        when(orderRepository.updateCouponInstanceIdIfAbsent(anyString(), anyString())).thenReturn(1);

        CheckoutConfirmRequest request = baseRequest(CHECKOUT_ID).setCouponTemplateId("TPL-1").build();
        service.confirm(request);

        ArgumentCaptor<OrderEntity> captor = ArgumentCaptor.forClass(OrderEntity.class);
        verify(orderRepository).insert(captor.capture());
        OrderEntity inserted = captor.getValue();
        assertThat(inserted.getShippingFee()).as("落庫的運費").isEqualTo(0L);
        assertThat(inserted.getTotalOriginalAmount()).isEqualTo(1000L);
        assertThat(inserted.getTotalActualAmount()).as("實付 = 小計 − 折扣 + 運費 0").isEqualTo(900L);
        assertThat(inserted.getDiscountAmount()).isEqualTo(100L);
        assertThat(inserted.getShippingMethod()).isNull();
        assertThat(inserted.getShippingFeePayer()).isNull();
        assertThat(inserted.getCvsStoreId()).isNull();
        assertThat(inserted.getShippingArea()).isNull();
        assertThat(inserted.getSenderCity()).isNull();
        assertThat(inserted.getDimensionSum()).isNull();
    }

    @Test
    @DisplayName("RFQ 建單的政策與結帳同一支 resolver：SELLER_MANAGED")
    void rfqCreationUsesTheSameResolver() {
        when(orderServiceSellerClient.getSellerMeta(anyLong()))
                .thenReturn(SellerMeta.newBuilder()
                        .setCanAcceptOrders(true)
                        .setPayuniMerId("HAWK" + STORE_ID)
                        .build());

        orderService.createRfqOrder(BUYER_ID, STORE_ID, 7001L, 3000L, 100L,
                null, "雞蛋 12 公斤", 2900L, TEMP, "PLATFORM");

        ArgumentCaptor<OrderEntity> captor = ArgumentCaptor.forClass(OrderEntity.class);
        verify(orderRepository).insert(captor.capture());
        OrderEntity inserted = captor.getValue();
        assertThat(inserted.getFulfillmentMode()).isEqualTo("SELLER_MANAGED");
        assertThat(inserted.getCommerceModel()).isEqualTo("SELLER_DIRECT");
        assertThat(inserted.getPolicyVersion()).isEqualTo("v1-foundation");
        assertThat(inserted.getShippingMethod()).isNull();
        assertThat(inserted.getShippingFeePayer()).isNull();
    }

    @Test
    @DisplayName("resolver 不收配送方式，一律回 SELLER_MANAGED")
    void resolverAlwaysReturnsSellerManaged() {
        assertThat(new OrderPolicyResolver().resolve().fulfillmentMode()).isEqualTo("SELLER_MANAGED");
    }

    @Test
    @DisplayName("快照缺政策區塊 ⇒ confirm 中止，不得用預設值建單")
    void missingPolicyInSnapshotAbortsInsteadOfDefaulting() {
        when(valueOperations.getAndDelete(anyString()))
                .thenReturn("{\"subtotal\":1000,\"shippingFee\":0,\"totalAmount\":1000}");

        try {
            service.confirm(baseRequest(CHECKOUT_ID).build());
            org.junit.jupiter.api.Assertions.fail("快照缺政策卻建單成功——那正是 fail-closed 要擋的");
        } catch (io.github.will413028.hawkr.order.exception.OrderBusinessException expected) {
        }
        verify(orderRepository, org.mockito.Mockito.never()).insert(any());
    }

    private OrderEntity confirmAndCaptureInsertedOrder() {
        CheckoutPreviewData preview = service.preview(
                List.of(CheckoutItem.newBuilder()
                        .setSkuId(SKU_ID)
                        .setProductId(TestIds.id(9001L).toString())
                        .setQuantity("2")
                        .build()),
                TEMP, "", BUYER_ID, false);
        ArgumentCaptor<String> stored = ArgumentCaptor.forClass(String.class);
        verify(valueOperations).set(anyString(), stored.capture(), any(java.time.Duration.class));
        when(valueOperations.getAndDelete(anyString())).thenReturn(stored.getValue());

        service.confirm(baseRequest(preview.getCheckoutId()).build());

        ArgumentCaptor<OrderEntity> captor = ArgumentCaptor.forClass(OrderEntity.class);
        verify(orderRepository).insert(captor.capture());
        return captor.getValue();
    }

    private CheckoutConfirmRequest.Builder baseRequest(String checkoutId) {
        return CheckoutConfirmRequest.newBuilder()
                .setBuyerId(BUYER_ID)
                .setCheckoutId(checkoutId)
                .addItems(CheckoutItem.newBuilder()
                        .setSkuId(SKU_ID)
                        .setProductId(TestIds.id(9001L).toString())
                        .setQuantity("2")
                        .build())
                .setDeliveryTemp(TEMP)
                .setRecipientName("王小明")
                .setRecipientPhone("0912345678")
                .setShippingAddress("台北市中正區忠孝東路一段1號");
    }

    private ProductGrpcClient stockDeductingProductClient() {
        ProductGrpcClient client = mock(ProductGrpcClient.class);
        when(client.deductStock(anyString(), anyList()))
                .thenReturn(io.github.will413028.hawkr.product.grpc.StockOperationResponse.newBuilder()
                        .setStatus(io.github.will413028.hawkr.common.utils.code.StockOperationStatus.SUCCESS.value())
                        .build());
        return client;
    }
}
