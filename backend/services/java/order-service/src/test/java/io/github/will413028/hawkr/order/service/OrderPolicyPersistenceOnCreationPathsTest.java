package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.order.TestIds;
import io.github.will413028.hawkr.common.utils.code.ShippingMethod;
import io.github.will413028.hawkr.order.checkout.InvoiceIntakeResolver;
import io.github.will413028.hawkr.order.checkout.OrderPolicyResolver;
import io.github.will413028.hawkr.order.checkout.OrderPolicySnapshot;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.repository.OrderInvoiceSnapshotRepository;
import io.github.will413028.hawkr.order.repository.OrderItemRepository;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.order.repository.StockTxRecordRepository;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class OrderPolicyPersistenceOnCreationPathsTest {
    private OrderRepository orderRepository;
    private OrderCreationTxHandler handler;

    @BeforeAll
    static void initTsid() {
        try {
            TsidUtil.init(300, 0);
        } catch (Exception ignored) {
        }
    }

    @BeforeEach
    void setUp() {
        orderRepository = mock(OrderRepository.class);
        OrderConfig orderConfig = mock(OrderConfig.class);
        when(orderConfig.getPaymentDeadlineSeconds()).thenReturn(259200L);
        handler = new OrderCreationTxHandler(
                orderRepository,
                mock(OrderItemRepository.class),
                mock(StockTxRecordRepository.class),
                mock(OrderInvoiceSnapshotRepository.class),
                mock(OrderNoGenerator.class),
                orderConfig);
    }

    @Test
    @DisplayName("結帳路徑（createOrderInTxExtended）：五欄全部設在送進 insert 的那個 entity 上")
    void checkoutPathWritesAllSixPolicyColumns() {
        OrderPolicySnapshot policy = new OrderPolicyResolver().resolve();

        handler.createOrderInTxExtended(
                100L, 2001L, items(), 1000L, 1000L, "STX1", "CHK1",
                "3201", 0L,
                "王小明", "0912345678", "台北市中正區忠孝東路一段 1 號", "",
                "", "HAWK2001", 0L, InvoiceIntakeResolver.defaultSnapshot(), policy);

        assertSixColumns(capturedOrder(), "SELLER_MANAGED");
    }

    @Test
    @DisplayName("gRPC CreateOrder 路徑（createOrderInTx）：同樣五欄——只修結帳那一條等於修一半")
    void legacyGrpcPathWritesAllSixPolicyColumns() {
        OrderPolicySnapshot policy = new OrderPolicyResolver().resolve();

        handler.createOrderInTx(100L, 2001L, items(), 1000L, 1000L,
                "STX2", "CHK2", "3201", policy);

        assertSixColumns(capturedOrder(), "SELLER_MANAGED");
    }

    private OrderEntity capturedOrder() {
        ArgumentCaptor<OrderEntity> captor = ArgumentCaptor.forClass(OrderEntity.class);
        verify(orderRepository).insert(captor.capture());
        return captor.getValue();
    }

    private static void assertSixColumns(OrderEntity order, String expectedFulfillmentMode) {
        assertThat(order.getCommerceModel()).isEqualTo("SELLER_DIRECT");
        assertThat(order.getCollectionModel()).isEqualTo("SELLER_MERCHANT");
        assertThat(order.getFulfillmentMode()).isEqualTo(expectedFulfillmentMode);
        assertThat(order.getInvoiceModel()).isEqualTo("SELLER_TO_BUYER");
        assertThat(order.getPolicyVersion()).isEqualTo("v1-foundation");
    }

    private static List<OrderService.CreateOrderItemParam> items() {
        return List.of(new OrderService.CreateOrderItemParam(
                TestIds.id(5001L), "Apple", 2, 500L, 500L, 0L, "key/a.jpg", TestIds.id(9001L), "Apple Box"));
    }
}
