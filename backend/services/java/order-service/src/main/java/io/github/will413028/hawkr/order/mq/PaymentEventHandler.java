package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.utils.code.OrderEventType;
import java.util.UUID;
import io.github.will413028.hawkr.common.obs.context.ObsContext;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.FinancialLogType;
import io.github.will413028.hawkr.common.utils.code.OrderStatus;
import io.github.will413028.hawkr.common.utils.code.PaymentMethod;
import io.github.will413028.hawkr.common.utils.code.OutboxEventStatus;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.utils.code.PaymentEventType;
import io.github.will413028.hawkr.order.entity.AutoRefundTaskEntity;

import io.github.will413028.hawkr.order.entity.CouponConsumptionTaskEntity;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.entity.OrderOutboxEntity;
import io.github.will413028.hawkr.order.mq.dto.OrderPaidPayload;
import io.github.will413028.hawkr.order.util.HashUtil;
import io.github.will413028.hawkr.order.mq.dto.OrderSalesAccumulatedPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderSalesAccumulatedPayload.ProductSalesItem;
import io.github.will413028.hawkr.order.entity.OrderInvoiceSnapshotEntity;
import io.github.will413028.hawkr.order.repository.*;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import java.time.LocalDateTime;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;

@Service
public class PaymentEventHandler {
    private static final ObsLogger log = ObsLogger.forClass(PaymentEventHandler.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final String ZERO_AMOUNT_TRADE_NO_PREFIX = "ZERO-";

    private final OrderRepository orderRepository;
    private final OrderItemRepository orderItemRepository;
    private final PaymentEventDedupRepository dedupRepository;
    private final FinancialLogRepository financialLogRepository;
    private final AutoRefundTaskRepository autoRefundTaskRepository;
    private final CouponConsumptionTaskRepository couponConsumptionTaskRepository;
    private final OrderEventPublisher orderEventPublisher;
    private final OrderOutboxMapper orderOutboxMapper;
    private final OrderInvoiceSnapshotRepository orderInvoiceSnapshotRepository;
    private final io.github.will413028.hawkr.order.service.OrderService orderService;
    private final ObsContext obsContext;

    public PaymentEventHandler(
            OrderRepository orderRepository,
            OrderItemRepository orderItemRepository,
            PaymentEventDedupRepository dedupRepository,
            FinancialLogRepository financialLogRepository,
            AutoRefundTaskRepository autoRefundTaskRepository,
            CouponConsumptionTaskRepository couponConsumptionTaskRepository,
            OrderEventPublisher orderEventPublisher,
            OrderOutboxMapper orderOutboxMapper,
            OrderInvoiceSnapshotRepository orderInvoiceSnapshotRepository,
            io.github.will413028.hawkr.order.service.OrderService orderService,
            ObsContext obsContext
    ) {
        this.orderRepository = orderRepository;
        this.orderItemRepository = orderItemRepository;
        this.dedupRepository = dedupRepository;
        this.financialLogRepository = financialLogRepository;
        this.autoRefundTaskRepository = autoRefundTaskRepository;
        this.couponConsumptionTaskRepository = couponConsumptionTaskRepository;
        this.orderEventPublisher = orderEventPublisher;
        this.orderOutboxMapper = orderOutboxMapper;
        this.orderInvoiceSnapshotRepository = orderInvoiceSnapshotRepository;
        this.orderService = orderService;
        this.obsContext = obsContext;
    }

    @Transactional
    public void handlePaymentSuccess(JsonNode payload, String rawBody, String payloadHash) {
        String tradeNo = payload.path("trade_no").asText("");
        String orderId = payload.path("order_id").asText("");
        long amount = parseRequiredAmount(payload, orderId);
        String payTime = payload.path("pay_time").asText("");
        String paymentType = payload.path("payment_type").asText("");

        if (tradeNo.isEmpty() || orderId.isEmpty()) {
            log.error("PaymentEventHandler.paymentSuccess.invalid", "trade_no 或 order_id 為空");
            return;
        }
        if (amount < 0) {
            log.error("PaymentEventHandler.paymentSuccess.invalidAmount",
                    "付款金額不合法: amount=" + amount + ", orderId=" + orderId);
            return;
        }
        if (amount == 0 && !PaymentMethod.ZERO_AMOUNT.value().equals(paymentType)) {
            log.error("PaymentEventHandler.paymentSuccess.invalidZeroAmount",
                    "非 ZERO_AMOUNT 付款方式金額不可為 0: paymentType=" + paymentType + ", orderId=" + orderId);
            return;
        }

        int inserted = dedupRepository.insertIdempotent(tradeNo, orderId, PaymentEventType.PAYMENT_SUCCESS.value(), payloadHash);
        if (inserted == 0) {
            log.info("PaymentEventHandler.paymentSuccess.duplicate", "重複事件，忽略", "tradeNo", tradeNo);
            return;
        }

        OrderEntity order = orderRepository.findByOrderNoForUpdate(orderId);
        if (order == null) {
            log.error("PaymentEventHandler.paymentSuccess.orderNotFound", "訂單不存在: " + orderId);
            return;
        }

        String currentStatus = order.getStatus();

        if (OrderStatus.PENDING_PAYMENT.value().equals(currentStatus)) {
            handlePendingPaymentOrder(order, orderId, tradeNo, amount, payTime, paymentType);
        } else if (OrderStatus.CANCELLED.value().equals(currentStatus)) {
            handleCancelledOrderPayment(orderId, tradeNo, amount, paymentType);
        } else if (OrderStatus.PAID.value().equals(currentStatus)) {
            log.info("PaymentEventHandler.paymentSuccess.alreadyPaid", "訂單已付款，忽略", "orderNo", orderId);
        } else {
            log.info("PaymentEventHandler.paymentSuccess.unexpected",
                    "非預期訂單狀態: orderNo=" + orderId + ", status=" + currentStatus);
        }
    }

    @Transactional
    public void completeZeroAmountOrder(String orderNo) {
        ObjectNode payload = MAPPER.createObjectNode();
        payload.put("trade_no", ZERO_AMOUNT_TRADE_NO_PREFIX + orderNo);
        payload.put("order_id", orderNo);
        payload.put("amount", 0L);
        payload.put("payment_type", PaymentMethod.ZERO_AMOUNT.value());
        payload.put("pay_time", DateTimeUtils.nowUtc().toString());
        String body = payload.toString();
        handlePaymentSuccess(payload, body, HashUtil.sha256Hex(body));
    }

    private void handlePendingPaymentOrder(OrderEntity order, String orderId, String tradeNo, long amount, String payTime, String paymentType) {
        log.info("PaymentEventHandler.handlePending.start",
                "開始處理待付款訂單: orderNo=" + orderId
                        + ", checkoutId=" + order.getCheckoutId()
                        + ", couponInstanceId=" + order.getCouponInstanceId());

        LocalDateTime parsedPayTime = parsePayTime(payTime);
        String finalPaymentType = (paymentType != null && !paymentType.isEmpty()) ? paymentType : order.getPaymentMethod();
        int updated = orderRepository.updatePaymentConfirmed(
                orderId,
                OrderStatus.PENDING_PAYMENT.value(),
                OrderStatus.PAID.value(),
                tradeNo,
                parsedPayTime,
                finalPaymentType
        );
        if (updated == 0) {
            log.error("PaymentEventHandler.handlePending.updateFailed",
                    "付款確認更新失敗（狀態可能已變更）: orderNo=" + orderId);
            return;
        }
        order.setStatus(OrderStatus.PAID.value());
        order.setTransactionId(tradeNo);
        order.setPayTime(parsedPayTime);
        if (finalPaymentType != null) {
            order.setPaymentMethod(finalPaymentType);
        }
        log.info("PaymentEventHandler.handlePending.orderUpdated", "訂單狀態已更新為 PAID", "orderNo", orderId);

        financialLogRepository.insertIdempotent(
                TsidUtil.generate(),
                orderId,
                FinancialLogType.RECEIPT.value(),
                amount,
                tradeNo
        );
        log.info("PaymentEventHandler.handlePending.financialLogInserted", "財務日誌已寫入", "orderNo", orderId);

        String couponInstanceId = order.getCouponInstanceId();
        if (couponInstanceId != null && !couponInstanceId.isEmpty()) {
            CouponConsumptionTaskEntity couponTask = new CouponConsumptionTaskEntity();
            couponTask.setTaskId(TsidUtil.generate());
            couponTask.setOrderNo(orderId);
            couponTask.setTaskType(OrderConstants.COUPON_TASK_TYPE_CONSUME);
            couponTask.setCouponInstanceId(couponInstanceId);
            couponTask.setBuyerId(order.getBuyerId());
            couponTask.setStatus(OrderConstants.TASK_STATUS_PENDING);
            couponTask.setRetryCount(0);
            couponTask.setMaxRetryCount(OrderConstants.DEFAULT_MAX_RETRY_COUNT);
            couponTask.setNextRetryTime(DateTimeUtils.nowUtc());
            couponConsumptionTaskRepository.insert(couponTask);
            log.info("PaymentEventHandler.handlePending.couponTaskCreated",
                    "優惠券核銷任務已建立: orderNo=" + orderId + ", couponInstanceId=" + couponInstanceId);
        } else {
            log.info("PaymentEventHandler.handlePending.noCouponTask", "無 couponInstanceId，跳過優惠券核銷任務", "orderNo", orderId);
        }

        log.info("PaymentEventHandler.paymentSuccess.paid", "訂單付款成功", "orderNo", orderId);

        orderEventPublisher.emitSellerOrderUpdated(
                order.getStoreId(), orderId, OrderEventPublisher.SRC_PAYUNI_WEBHOOK,
                OrderStatus.PENDING_PAYMENT.value(), OrderStatus.PAID.value());

        String shippingMethod = order.getShippingMethod() != null ? order.getShippingMethod() : "";
        OrderInvoiceSnapshotEntity invoiceSnapshot =
                orderInvoiceSnapshotRepository.findLatestByOrderNo(orderId);
        if (invoiceSnapshot == null) {
            log.warn("PaymentEventHandler.handlePending.invoiceSnapshotMissing",
                    "訂單無發票快照（V12 之前的訂單屬正常；之後的訂單代表建單路徑漏寫）",
                    "orderNo", orderId);
        }
        OrderPaidPayload corePaid = new OrderPaidPayload(
                orderId, shippingMethod, DateTimeUtils.nowUtc().toString(),
                order.getBuyerId(), null, order.getStoreId(), order.getTotalActualAmount(),
                null, null, null, null,
                obsContext.getCorrelationIdOrNull(),
                invoiceSnapshot == null ? null : String.valueOf(invoiceSnapshot.getId()));
        OrderOutboxEntity paidOutbox = new OrderOutboxEntity();
        paidOutbox.setAggregateId(orderId);
        paidOutbox.setEventType(OrderEventType.ORDER_PAID.value());
        paidOutbox.setExchange(MqConstants.EXCHANGE_ORDER);
        paidOutbox.setRoutingKey(MqConstants.ROUTING_KEY_ORDER_PAID);
        paidOutbox.setStatus(OutboxEventStatus.PENDING.value());
        paidOutbox.setRetryCount(0);
        try {
            paidOutbox.setPayload(MAPPER.writeValueAsString(corePaid));
        } catch (com.fasterxml.jackson.core.JsonProcessingException e) {
            throw new IllegalStateException("order.paid payload 序列化失敗 orderNo=" + orderId, e);
        }
        orderOutboxMapper.insert(paidOutbox);

        Map<UUID, Integer> productQtyMap = orderItemRepository.findByOrderNo(orderId).stream()
                .filter(item -> item.getProductId() != null)
                .collect(Collectors.groupingBy(
                        item -> item.getProductId(),
                        Collectors.summingInt(item -> item.getQuantity())));
        List<ProductSalesItem> salesItems = productQtyMap.entrySet().stream()
                .map(e -> new ProductSalesItem(e.getKey(), e.getValue()))
                .collect(Collectors.toList());
        if (salesItems.isEmpty()) {
            log.warn("PaymentEventHandler.paymentSuccess.noSalesItems",
                    "找不到訂單明細，跳過 sales.accumulated 發布", "orderNo", orderId);
        } else {
            OrderSalesAccumulatedPayload salesPayload = new OrderSalesAccumulatedPayload(
                    orderId, DateTimeUtils.nowUtc().toString(), salesItems);
            OrderOutboxEntity salesOutbox = new OrderOutboxEntity();
            salesOutbox.setAggregateId(orderId);
            salesOutbox.setEventType(OrderEventType.ORDER_SALES_ACCUMULATED.value());
            salesOutbox.setExchange(MqConstants.EXCHANGE_ORDER);
            salesOutbox.setRoutingKey(MqConstants.ROUTING_KEY_ORDER_SALES_ACCUMULATED);
            salesOutbox.setStatus(OutboxEventStatus.PENDING.value());
            salesOutbox.setRetryCount(0);
            try {
                salesOutbox.setPayload(MAPPER.writeValueAsString(salesPayload));
            } catch (com.fasterxml.jackson.core.JsonProcessingException e) {
                throw new IllegalStateException(
                        "order.sales.accumulated payload 序列化失敗 orderNo=" + orderId, e);
            }
            orderOutboxMapper.insert(salesOutbox);
        }
    }

    private void handleCancelledOrderPayment(String orderId, String tradeNo, long amount, String paymentType) {
        if (PaymentMethod.ZERO_AMOUNT.value().equals(paymentType)) {
            log.warn("PaymentEventHandler.cancelledOrderPayment.zeroAmountIgnored",
                    "零元訂單已 CANCELLED 仍收到 payment.success，理論不該發生 — 跳過 auto_refund_task 建立, orderNo=" + orderId);
            return;
        }

        AutoRefundTaskEntity task = new AutoRefundTaskEntity();
        task.setTaskId(TsidUtil.generate());
        task.setOrderNo(orderId);
        task.setTransactionId(tradeNo);
        task.setAmount(amount);
        task.setPaymentMethod(paymentType);
        task.setStatus(OrderConstants.TASK_STATUS_PENDING);
        task.setRetryCount(0);
        task.setMaxRetryCount(OrderConstants.DEFAULT_MAX_RETRY_COUNT);
        task.setNextRetryTime(DateTimeUtils.nowUtc());
        autoRefundTaskRepository.insert(task);
        log.info("PaymentEventHandler.paymentSuccess.cancelled",
                "訂單已取消但收到付款，建立自動退款任務: paymentType=" + paymentType,
                "orderNo", orderId);
    }

    public void handlePaymentFailed(String orderId) {
        if (orderId.isEmpty()) {
            log.error("PaymentEventHandler.paymentFailed.invalid", "order_id 為空");
            return;
        }
        int updated = orderRepository.incrementPaymentAttempts(orderId);
        if (updated > 0) {
            log.info("PaymentEventHandler.paymentFailed.counted",
                    "付款失敗，已遞增嘗試次數", "orderNo", orderId);
        }
    }

    @Transactional
    public CancelInfo cancelExpiredOrderInTx(String orderNo, String cancelReason) {
        io.github.will413028.hawkr.common.utils.code.CodeMetaValidator.requireValidValue(
                io.github.will413028.hawkr.common.utils.code.OrderCancelReason.class, cancelReason, "cancelReason");

        OrderEntity order = orderRepository.findByOrderNoForUpdate(orderNo);
        if (order == null || !OrderStatus.PENDING_PAYMENT.value().equals(order.getStatus())) {
            return null;
        }
        int updated = orderRepository.cancelOrderByPaymentExpireCas(
                orderNo, OrderStatus.PENDING_PAYMENT.value(), OrderStatus.CANCELLED.value(), cancelReason);
        if (updated == 0) {
            log.info("PaymentEventHandler.cancelExpired.skip", "訂單狀態已變更，跳過取消", "orderNo", orderNo);
            return null;
        }
        orderRepository.clearProcessingDeadline(orderNo);
        orderService.insertCancelledOutbox(orderNo);
        orderService.enqueueCouponReleaseIfHeld(order);
        log.info("PaymentEventHandler.cancelExpired.success", "超時訂單已取消（TX 內）", "orderNo", orderNo);
        orderEventPublisher.emitSellerOrderUpdated(
                order.getStoreId(), orderNo, OrderEventPublisher.SRC_SYSTEM,
                OrderStatus.PENDING_PAYMENT.value(), OrderStatus.CANCELLED.value());
        return new CancelInfo(orderNo, order.getCheckoutId(),
                order.getBuyerId(), order.getCouponInstanceId());
    }

    public record CancelInfo(String orderNo, String checkoutId, long buyerId, String couponInstanceId) {}

    @Transactional
    public boolean cancelOrderIfPending(String orderNo, String reason) {
        OrderEntity order = orderRepository.findByOrderNoForUpdate(orderNo);
        if (order == null) {
            log.error("PaymentEventHandler.cancelOrder.notFound", "訂單不存在: " + orderNo);
            return false;
        }

        if (OrderStatus.PENDING_PAYMENT.value().equals(order.getStatus())) {
            int updated = orderRepository.cancelOrderByPaymentExpireCas(
                    orderNo, OrderStatus.PENDING_PAYMENT.value(), OrderStatus.CANCELLED.value(),
                    io.github.will413028.hawkr.common.utils.code.OrderCancelReason.PAYMENT_TIMEOUT.value());
            if (updated == 0) {
                log.info("PaymentEventHandler.cancelOrder.raceCondition", "訂單狀態已變更，跳過取消", "orderNo", orderNo);
                return false;
            }
            orderRepository.clearProcessingDeadline(orderNo);
            log.info("PaymentEventHandler.cancelOrder.success", reason + "，取消訂單", "orderNo", orderNo);
            orderEventPublisher.emitSellerOrderUpdated(
                    order.getStoreId(), orderNo, OrderEventPublisher.SRC_SYSTEM,
                    OrderStatus.PENDING_PAYMENT.value(), OrderStatus.CANCELLED.value());
            return true;
        }

        log.info("PaymentEventHandler.cancelOrder.skip",
                "訂單非待付款狀態，忽略: orderNo=" + orderNo + ", status=" + order.getStatus());
        return false;
    }

    private LocalDateTime parsePayTime(String payTimeStr) {
        try {
            if (payTimeStr.isEmpty()) return DateTimeUtils.nowUtc();
            return LocalDateTime.parse(payTimeStr.replace("Z", "").replace("T", "T"));
        } catch (Exception e) {
            return DateTimeUtils.nowUtc();
        }
    }

    private static long parseRequiredAmount(JsonNode payload, String orderId) {
        JsonNode node = payload.get("amount");
        if (node == null || node.isNull()) {
            throw new IllegalStateException("payment.success payload 缺少 amount, orderId=" + orderId);
        }
        if (node.isNumber()) {
            return node.longValue();
        }
        if (node.isTextual()) {
            try {
                return Long.parseLong(node.asText().trim());
            } catch (NumberFormatException e) {
                throw new IllegalStateException(
                        "payment.success payload amount 非合法數字: '" + node.asText() + "', orderId=" + orderId, e);
            }
        }
        throw new IllegalStateException(
                "payment.success payload amount 型別非法: " + node.getNodeType() + ", orderId=" + orderId);
    }
}
