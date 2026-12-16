package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import io.github.will413028.hawkr.order.service.OrderCountdownService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.amqp.support.AmqpHeaders;
import org.springframework.messaging.handler.annotation.Header;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.nio.charset.StandardCharsets;

@Component
public class AfterSalesCountdownConsumer {
    private static final ObsLogger log = ObsLogger.forClass(AfterSalesCountdownConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final OrderCountdownService countdownService;

    public AfterSalesCountdownConsumer(OrderCountdownService countdownService) {
        this.countdownService = countdownService;
    }

    @RabbitListener(queues = MqConstants.QUEUE_ORDER_AFTERSALES_COUNTDOWN, containerFactory = "manualAckContainerFactory")
    public void onCountdownEvent(Message message, Channel channel,
                                 @Header(AmqpHeaders.DELIVERY_TAG) long deliveryTag,
                                 @Header(AmqpHeaders.RECEIVED_ROUTING_KEY) String routingKey) throws IOException {
        String body = new String(message.getBody(), StandardCharsets.UTF_8);
        try {
            String orderNo = extractOrderNo(body);
            if (orderNo.isEmpty()) {
                log.warn("AfterSalesCountdownConsumer.invalid",
                        "payload 缺 orderNo，ACK skip", "routingKey", routingKey);
                channel.basicAck(deliveryTag, false);
                return;
            }

            if (!AfterSalesEventType.isValidValue(routingKey)) {
                log.warn("AfterSalesCountdownConsumer.unknownRoutingKey",
                        "未預期的 routing key，ACK skip", "routingKey", routingKey);
            } else {
                switch (AfterSalesEventType.fromValue(routingKey)) {
                    case CASE_APPLIED, APPEAL_SUBMITTED, CASE_AUTO_ESCALATED ->
                            countdownService.pause(orderNo, routingKey);
                    case CASE_REJECTED, CASE_AUTO_REJECTED, CASE_CANCELLED_BY_BUYER,
                         CASE_COUPON_COMPENSATED, PLATFORM_DECISION_MADE,
                         CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT ->
                            countdownService.tryResume(orderNo, routingKey);
                    default -> log.warn("AfterSalesCountdownConsumer.unhandledRoutingKey",
                            "已知但不處理的 routing key，ACK skip", "routingKey", routingKey);
                }
            }
        } catch (Exception e) {
            log.error("AfterSalesCountdownConsumer.error",
                    "處理失敗 routingKey=" + routingKey + " body=" + body, e);
        } finally {
            channel.basicAck(deliveryTag, false);
        }
    }

    private String extractOrderNo(String body) throws IOException {
        JsonNode root = MAPPER.readTree(body);
        String orderNo = root.path("order_no").asText("");
        if (orderNo.isEmpty()) {
            orderNo = root.path("data").path("order_no").asText("");
        }
        return orderNo;
    }
}
