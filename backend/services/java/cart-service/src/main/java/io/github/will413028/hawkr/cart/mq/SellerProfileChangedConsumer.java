package io.github.will413028.hawkr.cart.mq;

import io.github.will413028.hawkr.cart.service.CartCacheService;
import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.SellerEventType;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.stereotype.Component;

import java.io.IOException;

@Component
public class SellerProfileChangedConsumer {
    private static final ObsLogger log = ObsLogger.forClass(SellerProfileChangedConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final CartCacheService cartCacheService;

    public SellerProfileChangedConsumer(CartCacheService cartCacheService) {
        this.cartCacheService = cartCacheService;
    }

    @RabbitListener(
            queues = MqConstants.QUEUE_CART_SELLER_PROFILE_CHANGED,
            containerFactory = "manualAckContainerFactory"
    )
    public void onSellerProfileChanged(Message message, Channel channel) throws IOException {
        long deliveryTag = message.getMessageProperties().getDeliveryTag();
        String body = new String(message.getBody());

        try {
            JsonNode payload = MAPPER.readTree(body);
            String eventType = textOrEmpty(payload, "event_type");
            String storeIdStr = textOrEmpty(payload, "store_id");

            if (storeIdStr.isEmpty()) {
                log.warn("SellerProfileChangedConsumer.payload.missing",
                        "缺少 store_id body=" + body);
                channel.basicAck(deliveryTag, false);
                return;
            }
            if (!SellerEventType.SELLER_PROFILE_CHANGED.value().equals(eventType)) {
                log.warn("SellerProfileChangedConsumer.eventType.invalid",
                        "eventType 與 routing key 不一致 eventType=" + eventType);
                channel.basicAck(deliveryTag, false);
                return;
            }

            Long storeId = Long.parseLong(storeIdStr);
            cartCacheService.evictSellerMeta(storeId);
            channel.basicAck(deliveryTag, false);

        } catch (IllegalArgumentException e) {
            log.warn("SellerProfileChangedConsumer.parse.fail",
                    "payload 格式錯誤 body=" + body + " error=" + e.getMessage());
            channel.basicAck(deliveryTag, false);
        } catch (Exception e) {
            log.error("SellerProfileChangedConsumer.handle.fail",
                    "處理失敗，進 DLQ body=" + body, e);
            channel.basicNack(deliveryTag, false, false);
        }
    }

    private static String textOrEmpty(JsonNode node, String key) {
        JsonNode v = node.get(key);
        return v == null || v.isNull() ? "" : v.asText("");
    }
}
