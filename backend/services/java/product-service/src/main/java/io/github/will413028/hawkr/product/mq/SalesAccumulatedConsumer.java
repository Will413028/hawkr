package io.github.will413028.hawkr.product.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.mq.MqErrorHandler;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.entity.projection.ProductSellerRef;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import io.github.will413028.hawkr.product.repository.SalesCountEventDedupRepository;
import io.github.will413028.hawkr.product.service.ProductCacheService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.amqp.support.AmqpHeaders;
import org.springframework.messaging.handler.annotation.Header;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;

@Component
public class SalesAccumulatedConsumer {
    private static final ObsLogger log = ObsLogger.forClass(SalesAccumulatedConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final SalesAccumulator accumulator;
    private final ProductCacheService cacheService;
    private final ProductRepository productRepository;

    public SalesAccumulatedConsumer(SalesAccumulator accumulator,
                                    ProductCacheService cacheService,
                                    ProductRepository productRepository) {
        this.accumulator = accumulator;
        this.cacheService = cacheService;
        this.productRepository = productRepository;
    }

    @RabbitListener(queues = MqConstants.QUEUE_PRODUCT_ORDER_SALES_ACCUMULATED,
                    containerFactory = "manualAckContainerFactory")
    public void onSalesAccumulated(Message message, Channel channel,
                                   @Header(AmqpHeaders.DELIVERY_TAG) long deliveryTag) throws IOException {
        String body = new String(message.getBody(), StandardCharsets.UTF_8);
        String orderNo = "unknown";

        try {
            JsonNode root = MAPPER.readTree(body);
            orderNo = root.path("order_no").asText("");

            if (orderNo.isBlank()) {
                log.error("SalesAccumulatedConsumer.orderNo.missing",
                        "缺少 order_no，無法冪等去重，reject 進 DLQ body=" + body);
                channel.basicReject(deliveryTag, false);
                return;
            }

            JsonNode itemsNode = root.path("items");
            List<SalesItem> items = new ArrayList<>();
            for (JsonNode item : itemsNode) {
                Long productId = item.path("product_id").asLong();
                int quantity = item.path("quantity").asInt();
                if (productId <= 0 || quantity <= 0) continue;
                items.add(new SalesItem(productId, quantity));
            }

            if (items.isEmpty()) {
                log.warn("SalesAccumulatedConsumer.empty",
                        "items 為空或全部不合法，跳過", "orderNo", orderNo);
                channel.basicAck(deliveryTag, false);
                return;
            }

            items.sort(Comparator.comparingLong(SalesItem::productId));

            boolean applied = accumulator.applyAll(orderNo, items);
            if (!applied) {
                log.info("SalesAccumulatedConsumer.duplicate",
                        "重複事件，跳過累計，orderNo=" + orderNo, "orderNo", orderNo);
                channel.basicAck(deliveryTag, false);
                return;
            }

            evictProductCache(items);

            log.info("SalesAccumulatedConsumer.success",
                    "銷量累計完成，orderNo=" + orderNo + ", items=" + items.size(),
                    "orderNo", orderNo);
            channel.basicAck(deliveryTag, false);

        } catch (Exception e) {
            log.error("SalesAccumulatedConsumer.error",
                    "銷量累計失敗，orderNo=" + orderNo, e);
            MqErrorHandler.handleFailure(message, channel, deliveryTag, "SalesAccumulatedConsumer", e);
        }
    }

    private void evictProductCache(List<SalesItem> items) {
        try {
            List<Long> productIds = items.stream()
                    .map(SalesItem::productId)
                    .distinct()
                    .toList();
            productIds.forEach(pid -> cacheService.evictProductDetail(String.valueOf(pid)));
            List<Long> ownerIds = productRepository.findProductSellerRefs(productIds).stream()
                    .map(ProductSellerRef::sellerId)
                    .filter(java.util.Objects::nonNull)
                    .toList();
            cacheService.evictProductListForWriteBatch(ownerIds);
        } catch (Exception e) {
            log.warn("SalesAccumulatedConsumer.evict.skip",
                    "銷量快取清除失敗（不影響業務）: " + e.getMessage());
        }
    }

    @Component
    public static class SalesAccumulator {
        private final ProductRepository productRepository;
        private final SalesCountEventDedupRepository dedupRepository;

        public SalesAccumulator(ProductRepository productRepository,
                                SalesCountEventDedupRepository dedupRepository) {
            this.productRepository = productRepository;
            this.dedupRepository = dedupRepository;
        }

        @Transactional
        public boolean applyAll(String orderNo, List<SalesItem> sortedItems) {
            if (dedupRepository.insertIfAbsent(orderNo) == 0) {
                return false;
            }
            for (SalesItem it : sortedItems) {
                productRepository.incrementSalesCount(it.productId(), it.quantity());
            }
            return true;
        }
    }

    public record SalesItem(Long productId, int quantity) {}
}
