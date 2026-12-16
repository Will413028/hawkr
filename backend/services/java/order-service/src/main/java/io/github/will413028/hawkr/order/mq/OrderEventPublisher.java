package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.OrderEventType;
import io.github.will413028.hawkr.common.utils.code.SellerWorkspaceEventType;
import io.github.will413028.hawkr.order.mq.dto.PayoutCompletedPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderPaidPayload;
import io.github.will413028.hawkr.order.mq.dto.SellerOrderUpdatedPayload;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.stereotype.Component;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

@Component
public class OrderEventPublisher {
    private static final ObsLogger log = ObsLogger.forClass(OrderEventPublisher.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final ObsRabbitPublisher obsRabbitPublisher;
    private final OrderRepository orderRepository;

    public OrderEventPublisher(ObsRabbitPublisher obsRabbitPublisher, OrderRepository orderRepository) {
        this.obsRabbitPublisher = obsRabbitPublisher;
        this.orderRepository = orderRepository;
    }

    public void publishOrderPaid(OrderPaidPayload payload) {
        publish(MqConstants.EXCHANGE_ORDER,
                MqConstants.ROUTING_KEY_ORDER_PAID,
                payload,
                OrderEventType.ORDER_PAID.value(),
                payload.orderNo());
    }

    public void publishPayoutCompleted(PayoutCompletedPayload payload) {
        publish(MqConstants.EXCHANGE_ORDER,
                MqConstants.ROUTING_KEY_PAYOUT_COMPLETED,
                payload,
                OrderEventType.PAYOUT_COMPLETED.value(),
                payload.orderNo());
    }

    public static final String SRC_PAYUNI_WEBHOOK = "payuni_webhook";
    public static final String SRC_AFTER_SALE = "after_sale";
    public static final String SRC_SYSTEM = "system";

    public void emitSellerOrderUpdated(String orderNo, String source,
                                       String previousStatus, String status) {
        Long storeId = orderRepository.findStoreIdByOrderNo(orderNo);
        emitSellerOrderUpdated(storeId, orderNo, source, previousStatus, status);
    }

    public void emitSellerOrderUpdated(Long storeId, String orderNo, String source,
                                       String previousStatus, String status) {
        if (storeId == null || storeId <= 0 || orderNo == null || orderNo.isEmpty()) {
            log.warn("OrderEventPublisher.emitSellerOrderUpdated.skip",
                    "缺 storeId 或 orderNo，跳過 seller.order.updated"
                            + " storeId=" + storeId + " orderNo=" + orderNo);
            return;
        }
        SellerOrderUpdatedPayload payload = new SellerOrderUpdatedPayload(
                storeId, orderNo, source, previousStatus, status,
                DateTimeUtils.formatIso8601(DateTimeUtils.nowUtc()));
        if (TransactionSynchronizationManager.isSynchronizationActive()) {
            TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                @Override
                public void afterCommit() {
                    publishSellerOrderUpdated(payload);
                }
            });
        } else {
            publishSellerOrderUpdated(payload);
        }
    }

    private void publishSellerOrderUpdated(SellerOrderUpdatedPayload payload) {
        publish(MqConstants.EXCHANGE_SELLER_WORKSPACE,
                MqConstants.ROUTING_KEY_SELLER_ORDER_UPDATED,
                payload,
                SellerWorkspaceEventType.SELLER_ORDER_UPDATED.value(),
                payload.orderNo());
    }

    private void publish(String exchange, String routingKey, Object payload, String eventType, String orderNo) {
        try {
            byte[] body = MAPPER.writeValueAsBytes(payload);
            obsRabbitPublisher.publish(exchange, routingKey, body, eventType);
            log.info("OrderEventPublisher.publish.success",
                    "事件發布成功，eventType=" + eventType, "orderNo", orderNo);
        } catch (Exception e) {
            log.error("OrderEventPublisher.publish.error",
                    "事件發布失敗，eventType=" + eventType + ", orderNo=" + orderNo, e);
        }
    }
}
