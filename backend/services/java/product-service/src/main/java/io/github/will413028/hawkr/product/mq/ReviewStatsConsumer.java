package io.github.will413028.hawkr.product.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.service.ReviewStatsService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.math.BigDecimal;
import java.math.RoundingMode;

@Component
public class ReviewStatsConsumer {
    private static final ObsLogger log = ObsLogger.forClass(ReviewStatsConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final ReviewStatsService reviewStatsService;

    public ReviewStatsConsumer(ReviewStatsService reviewStatsService) {
        this.reviewStatsService = reviewStatsService;
    }

    @RabbitListener(
        queues = MqConstants.QUEUE_PRODUCT_REVIEW_STATS,
        containerFactory = "manualAckContainerFactory"
    )
    public void onReviewStatsChanged(Message message, Channel channel) throws IOException {
        long deliveryTag = message.getMessageProperties().getDeliveryTag();
        String body = new String(message.getBody());

        try {
            JsonNode payload = MAPPER.readTree(body);
            String productIdStr = textOrEmpty(payload, "product_id");
            if (productIdStr.isEmpty() || "0".equals(productIdStr)) {
                log.warn("ReviewStatsConsumer.payload.missing", "缺少 productId body=" + body);
                channel.basicAck(deliveryTag, false);
                return;
            }
            Long productId = Long.parseLong(productIdStr);
            JsonNode ratingNode = payload.get("product_avg_rating");
            JsonNode countNode = payload.get("product_review_count");
            if (ratingNode == null || !ratingNode.isNumber()) {
                throw new IllegalStateException("product_avg_rating 缺失或非數字: " + ratingNode
                        + ", productId=" + productId);
            }
            if (countNode == null || !countNode.isNumber()) {
                throw new IllegalStateException("product_review_count 缺失或非數字: " + countNode
                        + ", productId=" + productId);
            }
            BigDecimal rating = BigDecimal.valueOf(ratingNode.asDouble())
                    .setScale(2, RoundingMode.HALF_UP);
            long reviewCount = countNode.asLong();

            reviewStatsService.applyReviewStats(productId, rating, reviewCount);
            channel.basicAck(deliveryTag, false);

        } catch (IllegalArgumentException e) {
            log.warn("ReviewStatsConsumer.parse.fail",
                    "payload 格式錯誤 body=" + body + " error=" + e.getMessage());
            channel.basicAck(deliveryTag, false);
        } catch (Exception e) {
            log.error("ReviewStatsConsumer.handle.fail", "處理失敗，進 DLQ body=" + body, e);
            channel.basicNack(deliveryTag, false, false);
        }
    }

    private static String textOrEmpty(JsonNode node, String key) {
        JsonNode v = node.get(key);
        return v == null || v.isNull() ? "" : v.asText("");
    }
}
