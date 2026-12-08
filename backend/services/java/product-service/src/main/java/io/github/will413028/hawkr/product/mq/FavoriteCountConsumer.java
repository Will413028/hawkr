package io.github.will413028.hawkr.product.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.BuyerEventType;
import io.github.will413028.hawkr.product.service.FavoriteCountService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.stereotype.Component;

import java.io.IOException;

@Component
public class FavoriteCountConsumer {
    private static final ObsLogger log = ObsLogger.forClass(FavoriteCountConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final FavoriteCountService favoriteCountService;

    public FavoriteCountConsumer(FavoriteCountService favoriteCountService) {
        this.favoriteCountService = favoriteCountService;
    }

    @RabbitListener(
        queues = MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_ADDED,
        containerFactory = "manualAckContainerFactory"
    )
    public void onFavoriteAdded(Message message, Channel channel) throws IOException {
        handle(message, channel, +1, BuyerEventType.BUYER_FAVORITE_ADDED.value());
    }

    @RabbitListener(
        queues = MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_REMOVED,
        containerFactory = "manualAckContainerFactory"
    )
    public void onFavoriteRemoved(Message message, Channel channel) throws IOException {
        handle(message, channel, -1, BuyerEventType.BUYER_FAVORITE_REMOVED.value());
    }

    private void handle(Message message, Channel channel, int delta, String expectedEventType) throws IOException {
        long deliveryTag = message.getMessageProperties().getDeliveryTag();
        String body = new String(message.getBody());

        try {
            JsonNode payload = MAPPER.readTree(body);
            String eventIdStr   = textOrEmpty(payload, "event_id");
            String eventType    = textOrEmpty(payload, "event_type");
            String productIdStr = textOrEmpty(payload, "product_id");

            if (eventIdStr.isEmpty() || productIdStr.isEmpty()) {
                log.warn("FavoriteCountConsumer.payload.missing",
                        "缺少必要欄位 body=" + body);
                channel.basicAck(deliveryTag, false);
                return;
            }
            if (!BuyerEventType.isValidValue(eventType) || !expectedEventType.equals(eventType)) {
                log.warn("FavoriteCountConsumer.eventType.invalid",
                        "eventType 與 routing key 不一致 eventType=" + eventType
                                + " expected=" + expectedEventType);
                channel.basicAck(deliveryTag, false);
                return;
            }

            java.util.UUID.fromString(eventIdStr);
            Long productId = Long.parseLong(productIdStr);

            favoriteCountService.applyCountUpdate(eventIdStr, eventType, productId, delta);
            channel.basicAck(deliveryTag, false);

        } catch (IllegalArgumentException e) {
            log.warn("FavoriteCountConsumer.parse.fail",
                    "payload 格式錯誤 body=" + body + " error=" + e.getMessage());
            channel.basicAck(deliveryTag, false);
        } catch (Exception e) {
            log.error("FavoriteCountConsumer.handle.fail",
                    "處理失敗，進 DLQ body=" + body, e);
            channel.basicNack(deliveryTag, false, false);
        }
    }

    private static String textOrEmpty(JsonNode node, String key) {
        JsonNode v = node.get(key);
        return v == null || v.isNull() ? "" : v.asText("");
    }
}
