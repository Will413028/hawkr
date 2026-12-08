package io.github.will413028.hawkr.product.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.SellerEventType;
import io.github.will413028.hawkr.product.service.SellerProductOffShelfService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.stereotype.Component;

import java.io.IOException;

@Component
public class SellerDeletedConsumer {
    private static final ObsLogger log = ObsLogger.forClass(SellerDeletedConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final SellerProductOffShelfService offShelfService;

    public SellerDeletedConsumer(SellerProductOffShelfService offShelfService) {
        this.offShelfService = offShelfService;
    }

    @RabbitListener(
        queues = MqConstants.QUEUE_PRODUCT_SELLER_DELETED,
        containerFactory = "manualAckContainerFactory"
    )
    public void onSellerDeleted(Message message, Channel channel) throws IOException {
        long deliveryTag = message.getMessageProperties().getDeliveryTag();
        String body = new String(message.getBody());

        try {
            JsonNode payload = MAPPER.readTree(body);
            String eventType = textOrEmpty(payload, "event_type");
            String sellerIdStr = textOrEmpty(payload, "store_id");
            if (sellerIdStr.isEmpty()) {
                sellerIdStr = textOrEmpty(payload, "sellerAccountId");
            }
            if (sellerIdStr.isEmpty()) {
                sellerIdStr = textOrEmpty(payload, "accountId");
            }

            if (sellerIdStr.isEmpty()) {
                log.warn("SellerDeletedConsumer.payload.missing",
                        "缺少 store_id/accountId body=" + body);
                channel.basicAck(deliveryTag, false);
                return;
            }
            if (!SellerEventType.SELLER_DELETED.value().equals(eventType)) {
                log.warn("SellerDeletedConsumer.eventType.invalid",
                        "eventType 與 routing key 不一致 eventType=" + eventType);
                channel.basicAck(deliveryTag, false);
                return;
            }

            Long storeId = Long.parseLong(sellerIdStr);
            offShelfService.offShelfAllByMerchant(storeId);
            channel.basicAck(deliveryTag, false);

        } catch (IllegalArgumentException e) {
            log.warn("SellerDeletedConsumer.parse.fail",
                    "payload 格式錯誤 body=" + body + " error=" + e.getMessage());
            channel.basicAck(deliveryTag, false);
        } catch (Exception e) {
            log.error("SellerDeletedConsumer.handle.fail",
                    "處理失敗，進 DLQ body=" + body, e);
            channel.basicNack(deliveryTag, false, false);
        }
    }

    private static String textOrEmpty(JsonNode node, String key) {
        JsonNode v = node.get(key);
        return v == null || v.isNull() ? "" : v.asText("");
    }
}
