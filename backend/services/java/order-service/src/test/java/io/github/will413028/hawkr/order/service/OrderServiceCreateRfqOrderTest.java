package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.order.TestIds;
import io.github.will413028.hawkr.order.checkout.OrderPolicySnapshot;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.order.grpc.client.CartGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.ProductGrpcClient;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.order.repository.StockTxRecordRepository;
import io.micrometer.core.instrument.simple.SimpleMeterRegistry;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.time.LocalDateTime;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

class OrderServiceCreateRfqOrderTest {
    private OrderRepository orderRepository;
    private OrderCreationTxHandler txHandler;
    private ProductGrpcClient productGrpcClient;
    private CartGrpcClient cartGrpcClient;
    private StockTxRecordRepository stockTxRecordRepository;
    private OrderService orderService;
    private io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient sellerGrpcClient;

    private static final long ACCEPTANCE_ID = 7505210956461375488L;
    private static final long SETTLEMENT_STORE_ID = 9001L;

    @BeforeAll
    static void initTsid() {
        try {
            TsidUtil.init(301, 0);
        } catch (Exception ignored) {
        }
    }

    @BeforeEach
    void setUp() {
        orderRepository = mock(OrderRepository.class);
        txHandler = mock(OrderCreationTxHandler.class);
        productGrpcClient = mock(ProductGrpcClient.class);
        cartGrpcClient = mock(CartGrpcClient.class);
        stockTxRecordRepository = mock(StockTxRecordRepository.class);
        sellerGrpcClient = mock(io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient.class);
        when(sellerGrpcClient.getSellerMeta(anyLong())).thenReturn(
                io.github.will413028.hawkr.seller.grpc.SellerMeta.newBuilder().setCanAcceptOrders(true).build());

        orderService = new OrderService(
                orderRepository, mock(io.github.will413028.hawkr.order.repository.OrderItemRepository.class),
                mock(io.github.will413028.hawkr.order.repository.RefundRequestRepository.class),
                mock(io.github.will413028.hawkr.order.repository.FinancialLogRepository.class),
                stockTxRecordRepository,
                mock(io.github.will413028.hawkr.order.repository.CartCleanupRetryTaskRepository.class),
                mock(io.github.will413028.hawkr.order.repository.AutoRefundTaskRepository.class),
                mock(OrderNoGenerator.class), productGrpcClient, cartGrpcClient,
                mock(OrderConfig.class), mock(io.github.will413028.hawkr.order.mq.OrderEventPublisher.class),
                sellerGrpcClient,
                mock(io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient.class),
                mock(io.github.will413028.hawkr.order.grpc.client.AfterSalesGrpcClient.class),
                mock(OrderCompletionTxHandler.class), txHandler,
                mock(io.github.will413028.hawkr.order.repository.OrderOutboxMapper.class),
                new io.github.will413028.hawkr.order.checkout.OrderPolicyResolver(),
                mock(io.github.will413028.hawkr.order.service.CouponReleaseService.class),
                new SimpleMeterRegistry());

        OrderEntity created = new OrderEntity();
        created.setOrderNo("RFQ20260914001");
        created.setPaymentDeadline(LocalDateTime.of(2026, 9, 17, 10, 0));
        when(txHandler.createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(), anyLong(), anyLong(),
                any(), any(), any())).thenReturn(created);
    }

    @Test
    @DisplayName("EXTERNAL lane 走賣家直營：結算 store 就是賣方，⛔ 不得退回受託代銷四值")
    void externalLaneWritesSellerDirectPolicy() {
        orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        OrderPolicySnapshot policy = capturedPolicy();
        assertThat(policy.commerceModel())
                .as("⛔ 退回 PLATFORM_CONSIGNMENT ＝ 又一次繞過 OrderPolicyResolver 刻意關掉的閘門："
                        + "撥款指示費的費率未經契約確認、賣家→平台的進項發票軸未落地，"
                        + "而三條 CHECK 只驗五欄彼此一致、不會擋下它")
                .isEqualTo("SELLER_DIRECT");
        assertThat(policy.collectionModel()).isEqualTo("SELLER_MERCHANT");
        assertThat(policy.invoiceModel())
                .as("開票 issuer 必須與收款主體一致（chk_orders_invoice_collection）")
                .isEqualTo("SELLER_TO_BUYER");
        assertThat(policy.fulfillmentMode()).isEqualTo("SELLER_MANAGED");
    }

    @Test
    @DisplayName("EXTERNAL lane 查結算 store 的可接單狀態，mer_id 留空（收款走 payment 模組）")
    void externalLaneChecksSettlementStoreAndWritesNoMerId() {
        orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        verify(sellerGrpcClient).getSellerMeta(SETTLEMENT_STORE_ID);
        verify(txHandler).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(),
                anyLong(), anyLong(), anyString(), anyString(), any());
    }

    @Test
    @DisplayName("不碰庫存、不碰購物車：站外的貨不在平台手上")
    void neverTouchesStockOrCart() {
        orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        verifyNoInteractions(productGrpcClient);
        verifyNoInteractions(cartGrpcClient);
        verifyNoInteractions(stockTxRecordRepository);
    }

    @Test
    @DisplayName("單一品項、quantity 恆為 1：INT 表達不了賣家報價的小數數量")
    void writesExactlyOneItemWithQuantityOne() {
        orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        List<OrderService.CreateOrderItemParam> items = capturedItems();
        assertThat(items).hasSize(1);
        OrderService.CreateOrderItemParam item = items.get(0);
        assertThat(item.quantity()).isEqualTo(1);
        assertThat(item.unitPrice()).isEqualTo(30000L);
        assertThat(item.listPrice()).isEqualTo(30000L);
        assertThat(item.shareDiscount()).isEqualTo(0L);
        assertThat(item.skuName()).isEqualTo("文旦柚 200 公斤");
    }

    @Test
    @DisplayName("RFQ 明細是 non-catalog line：sku_id 為 NULL，不指向任何 product_sku")
    void writesNonCatalogLineWithNullSkuId() {
        orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        OrderService.CreateOrderItemParam item = capturedItems().get(0);
        assertThat(item.skuId()).isNull();
        assertThat(item.skuName()).isEqualTo("文旦柚 200 公斤");
    }

    @Test
    @DisplayName("wire 上真的帶了 sku_id 就照帶：放寬不等於忽略")
    void honoursSkuIdWhenCallerProvidesOne() {
        orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, TestIds.id(5150L), "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        assertThat(capturedItems().get(0).skuId()).isEqualTo(TestIds.id(5150L));
    }

    @Test
    @DisplayName("運費照報價帶入，且 acceptance_id 有落到命令上")
    void writesQuotedShippingFeeAndAcceptanceId() {
        orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        verify(txHandler).createRfqOrderInTx(
                org.mockito.ArgumentMatchers.eq(100L),
                org.mockito.ArgumentMatchers.eq(SETTLEMENT_STORE_ID),
                org.mockito.ArgumentMatchers.eq(ACCEPTANCE_ID),
                any(),
                org.mockito.ArgumentMatchers.eq(30800L),
                org.mockito.ArgumentMatchers.eq(800L),
                org.mockito.ArgumentMatchers.eq("3201"),
                org.mockito.ArgumentMatchers.eq(""),
                any());
    }

    @Test
    @DisplayName("冪等：已有同一個 acceptance 的訂單就回既有那張，不建第二張")
    void replaysExistingOrderForSameAcceptance() {
        OrderEntity existing = new OrderEntity();
        existing.setOrderNo("RFQ20260913009");
        existing.setPaymentDeadline(LocalDateTime.of(2026, 9, 16, 9, 0));
        when(orderRepository.findByAcceptanceId(ACCEPTANCE_ID)).thenReturn(existing);

        OrderService.RfqOrderResult result = orderService.createRfqOrder(
                100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL");

        assertThat(result.replayed()).isTrue();
        assertThat(result.orderNo()).isEqualTo("RFQ20260913009");
        verify(txHandler, never()).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(),
                anyLong(), anyLong(), anyString(), anyString(), any());
    }

    @Test
    @DisplayName("fail-closed：賣方 store 不可接單時不得建單（否則買家到付款時才被擋）")
    void failsClosedWhenStoreCannotAcceptOrders() {
        when(sellerGrpcClient.getSellerMeta(anyLong())).thenReturn(
                io.github.will413028.hawkr.seller.grpc.SellerMeta.newBuilder().setCanAcceptOrders(false).build());

        assertThatThrownBy(() -> orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "EXTERNAL"))
                .isInstanceOf(OrderBusinessException.class);

        verify(txHandler, never()).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(),
                anyLong(), anyLong(), anyString(), anyString(), any());
    }

    @Test
    @DisplayName("同一道 fail-closed 也蓋 PLATFORM lane：兩條 lane 同一個依據")
    void platformLaneAlsoFailsClosedWhenStoreCannotAcceptOrders() {
        when(sellerGrpcClient.getSellerMeta(anyLong())).thenReturn(
                io.github.will413028.hawkr.seller.grpc.SellerMeta.newBuilder().setCanAcceptOrders(false).build());

        assertThatThrownBy(() -> orderService.createRfqOrder(100L, 7489859548420286732L, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "PLATFORM"))
                .isInstanceOf(OrderBusinessException.class);

        verify(txHandler, never()).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(),
                anyLong(), anyLong(), anyString(), anyString(), any());
    }

    @Test
    @DisplayName("PLATFORM lane：政策五欄是賣家直營，不是 MoR——賣方就是那個平台賣家")
    void platformLaneWritesSellerDirectPolicy() {
        orderService.createRfqOrder(100L, 7489859548420286732L, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "PLATFORM");

        OrderPolicySnapshot policy = capturedPolicy();
        assertThat(policy.commerceModel()).isEqualTo("SELLER_DIRECT");
        assertThat(policy.collectionModel()).isEqualTo("SELLER_MERCHANT");
        assertThat(policy.invoiceModel()).isEqualTo("SELLER_TO_BUYER");
        assertThat(policy.fulfillmentMode()).isEqualTo("SELLER_MANAGED");
    }

    @Test
    @DisplayName("PLATFORM lane 一樣不扣庫存：賣家回價不綁 SKU，沒有可扣的可售量")
    void platformLaneAlsoNeverTouchesStock() {
        orderService.createRfqOrder(100L, 7489859548420286732L, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "PLATFORM");

        verifyNoInteractions(productGrpcClient);
        verifyNoInteractions(stockTxRecordRepository);
    }

    @Test
    @DisplayName("PLATFORM lane 一樣 mer_id 留空")
    void platformLaneWritesNoMerId() {
        orderService.createRfqOrder(100L, 7489859548420286732L, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "PLATFORM");

        verify(txHandler).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(),
                anyLong(), anyLong(), anyString(), anyString(), any());
    }

    @Test
    @DisplayName("未知 lane fail-closed：不猜賣方身分，因為猜錯不會有人發現")
    void unknownLaneFailsClosed() {
        assertThatThrownBy(() -> orderService.createRfqOrder(100L, SETTLEMENT_STORE_ID, ACCEPTANCE_ID,
                30800L, 800L, null, "文旦柚 200 公斤", 30000L, "3201", "WISH_POOL"))
                .isInstanceOf(OrderBusinessException.class);

        verify(txHandler, never()).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(),
                anyLong(), anyLong(), anyString(), anyString(), any());
    }

    @SuppressWarnings("unchecked")
    private List<OrderService.CreateOrderItemParam> capturedItems() {
        ArgumentCaptor<List<OrderService.CreateOrderItemParam>> captor = ArgumentCaptor.forClass(List.class);
        verify(txHandler).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), captor.capture(),
                anyLong(), anyLong(), anyString(), anyString(), any());
        return captor.getValue();
    }

    private OrderPolicySnapshot capturedPolicy() {
        ArgumentCaptor<OrderPolicySnapshot> captor = ArgumentCaptor.forClass(OrderPolicySnapshot.class);
        verify(txHandler).createRfqOrderInTx(anyLong(), anyLong(), anyLong(), any(),
                anyLong(), anyLong(), any(), anyString(), captor.capture());
        return captor.getValue();
    }
}
