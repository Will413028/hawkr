package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.OrderEventType;
import io.github.will413028.hawkr.common.utils.code.OrderStatus;
import io.github.will413028.hawkr.common.utils.code.OutboxEventStatus;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.GrantPaymentTaskEntity;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.entity.OrderOutboxEntity;
import io.github.will413028.hawkr.order.mq.OrderEventPublisher;
import io.github.will413028.hawkr.order.mq.dto.OrderCompletedPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderReceiptConfirmedPayload;
import io.github.will413028.hawkr.order.repository.GrantPaymentTaskRepository;
import io.github.will413028.hawkr.order.repository.OrderOutboxMapper;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class OrderCompletionTxHandler {

    private static final ObsLogger log = ObsLogger.forClass(OrderCompletionTxHandler.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final OrderRepository orderRepository;
    private final GrantPaymentTaskRepository grantPaymentTaskRepository;
    private final OrderEventPublisher eventPublisher;
    private final OrderOutboxMapper orderOutboxMapper;

    public OrderCompletionTxHandler(OrderRepository orderRepository,
                                    GrantPaymentTaskRepository grantPaymentTaskRepository,
                                    OrderEventPublisher eventPublisher,
                                    OrderOutboxMapper orderOutboxMapper) {
        this.orderRepository = orderRepository;
        this.grantPaymentTaskRepository = grantPaymentTaskRepository;
        this.eventPublisher = eventPublisher;
        this.orderOutboxMapper = orderOutboxMapper;
    }

    /**
     * 完成訂單（TX 內）：DELIVERED(40) → COMPLETED(50) + 建立撥款任務
     * + {@code order.completed} / {@code order.receipt_confirmed} 落 outbox（同事務原子）。
     *
     * @param receiptPhotoKeysJson buyer 上傳照片 objectKey 轉為 JSON 字串（null 表示無）
     * @return true=成功完成, false=冪等跳過（非 DELIVERED 或已完成）
     */
    @Transactional
    public boolean completeOrderInTx(String orderNo, String confirmType, String receiptPhotoKeysJson) {
        int rows = orderRepository.completeDeliveredOrder(orderNo, confirmType, receiptPhotoKeysJson);
        if (rows == 0) {
            log.info("OrderCompletionTxHandler.completeOrder.idempotent",
                    "訂單非 DELIVERED 狀態或已完成，跳過", "orderNo", orderNo);
            return false;
        }

        GrantPaymentTaskEntity task = new GrantPaymentTaskEntity();
        task.setTaskId(TsidUtil.generate());
        task.setOrderNo(orderNo);
        task.setConfirmType(confirmType);
        task.setStatus(OrderConstants.TASK_STATUS_PENDING);
        task.setRetryCount(0);
        task.setMaxRetryCount(OrderConstants.DEFAULT_MAX_RETRY_COUNT);
        grantPaymentTaskRepository.insert(task);

        insertCompletionOutbox(orderNo, confirmType);

        log.info("OrderCompletionTxHandler.completeOrder.success",
                "訂單完成，撥款任務已建立，confirmType=" + confirmType, "orderNo", orderNo);
        eventPublisher.emitSellerOrderUpdated(orderNo, OrderEventPublisher.SRC_SYSTEM,
                OrderStatus.DELIVERED.value(), OrderStatus.COMPLETED.value());
        return true;
    }

    private void insertCompletionOutbox(String orderNo, String confirmType) {
        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            throw new IllegalStateException(
                    "訂單完成 CAS 已成功但查無訂單，無法組 order.completed payload orderNo=" + orderNo);
        }

        OrderCompletedPayload completed = new OrderCompletedPayload(
                orderNo,
                String.valueOf(order.getBuyerId()),
                null,
                String.valueOf(order.getStoreId()),
                null,
                String.valueOf(order.getTotalActualAmount()),
                confirmType,
                DateTimeUtils.nowUtc().toString());

        insertOutbox(orderNo, OrderEventType.ORDER_COMPLETED.value(),
                MqConstants.ROUTING_KEY_ORDER_COMPLETED, completed);

        insertOutbox(orderNo, OrderEventType.ORDER_RECEIPT_CONFIRMED.value(),
                MqConstants.ROUTING_KEY_ORDER_RECEIPT_CONFIRMED,
                new OrderReceiptConfirmedPayload(orderNo, confirmType));
    }

    private void insertOutbox(String orderNo, String eventType, String routingKey, Object corePayload) {
        OrderOutboxEntity outbox = new OrderOutboxEntity();
        outbox.setAggregateId(orderNo);
        outbox.setEventType(eventType);
        outbox.setExchange(MqConstants.EXCHANGE_ORDER);
        outbox.setRoutingKey(routingKey);
        outbox.setStatus(OutboxEventStatus.PENDING.value());
        outbox.setRetryCount(0);
        try {
            outbox.setPayload(MAPPER.writeValueAsString(corePayload));
        } catch (JsonProcessingException e) {
            throw new IllegalStateException(
                    eventType + " payload 序列化失敗 orderNo=" + orderNo, e);
        }
        orderOutboxMapper.insert(outbox);
    }
}
