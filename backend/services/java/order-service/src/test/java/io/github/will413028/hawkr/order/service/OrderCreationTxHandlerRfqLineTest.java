package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.order.checkout.OrderPolicySnapshot;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.entity.OrderItemEntity;
import io.github.will413028.hawkr.order.repository.OrderInvoiceSnapshotRepository;
import io.github.will413028.hawkr.order.repository.OrderItemRepository;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.order.repository.StockTxRecordRepository;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.time.Duration;
import java.time.LocalDateTime;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class OrderCreationTxHandlerRfqLineTest {
    private static final long CATALOG_DEADLINE_SECONDS = 86400L;
    private static final long RFQ_DEADLINE_SECONDS = 43200L;

    private OrderRepository orderRepository;
    private OrderItemRepository orderItemRepository;
    private OrderCreationTxHandler handler;

    @BeforeAll
    static void initTsid() {
        try {
            TsidUtil.init(302, 0);
        } catch (IllegalStateException ignored) {
        }
    }

    @BeforeEach
    void setUp() {
        orderRepository = mock(OrderRepository.class);
        orderItemRepository = mock(OrderItemRepository.class);
        OrderNoGenerator orderNoGenerator = mock(OrderNoGenerator.class);
        when(orderNoGenerator.generateOrderNo()).thenReturn("RFQ20260921001");

        OrderConfig orderConfig = mock(OrderConfig.class);
        when(orderConfig.getPaymentDeadlineSeconds()).thenReturn(CATALOG_DEADLINE_SECONDS);
        when(orderConfig.getRfqPaymentDeadlineSeconds()).thenReturn(RFQ_DEADLINE_SECONDS);

        handler = new OrderCreationTxHandler(orderRepository, orderItemRepository,
                mock(StockTxRecordRepository.class), mock(OrderInvoiceSnapshotRepository.class),
                orderNoGenerator, orderConfig);
    }

    private OrderEntity createRfq() {
        List<OrderService.CreateOrderItemParam> items = List.of(
                new OrderService.CreateOrderItemParam(
                        null, "文旦柚 200 公斤", 1, 30000L, 30000L, 0L, "", null, null));
        return handler.createRfqOrderInTx(
                100L, 9001L, 7505210956461375488L, items,
                30800L, 800L, "3201", "HAWKAGENT01",
                new OrderPolicySnapshot("PLATFORM_CONSIGNMENT", "PLATFORM_AGENT_MERCHANT",
                        "SELLER_MANAGED", "PLATFORM_TO_BUYER", "v1-foundation"));
    }

    @Test
    @DisplayName("RFQ 訂單的付款期限是建單 +12h，不是結帳路徑的 24h（64 號 §6.4.11）")
    void rfqOrderUsesItsOwnTwelveHourPaymentDeadline() {
        LocalDateTime before = DateTimeUtils.nowUtc();

        OrderEntity order = createRfq();

        LocalDateTime after = DateTimeUtils.nowUtc();
        assertThat(order.getPaymentDeadline())
                .isAfterOrEqualTo(before.plusSeconds(RFQ_DEADLINE_SECONDS))
                .isBeforeOrEqualTo(after.plusSeconds(RFQ_DEADLINE_SECONDS));
        assertThat(Duration.between(before, order.getPaymentDeadline()))
                .isLessThan(Duration.ofSeconds(CATALOG_DEADLINE_SECONDS));
    }

    @Test
    @DisplayName("non-catalog 明細：sku_id 一路落到 order_items 都是 NULL，沒有被補成 0")
    void rfqLinePersistsNullSkuId() {
        createRfq();

        ArgumentCaptor<OrderItemEntity> captor = ArgumentCaptor.forClass(OrderItemEntity.class);
        verify(orderItemRepository).insert(captor.capture());
        OrderItemEntity item = captor.getValue();
        assertThat(item.getSkuId()).isNull();
        assertThat(item.getSkuName()).isEqualTo("文旦柚 200 公斤");
    }
}
