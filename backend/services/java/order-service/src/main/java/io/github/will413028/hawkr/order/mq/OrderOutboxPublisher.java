package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.buyer.grpc.BuyerDisplay;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.OrderEventType;
import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.entity.OrderOutboxEntity;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.order.mq.dto.OrderCancelledPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderCompletedPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderDeliveredPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderPaidPayload;
import io.github.will413028.hawkr.order.repository.OrderOutboxMapper;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;

@Component
public class OrderOutboxPublisher {
    private static final ObsLogger log = ObsLogger.forClass(OrderOutboxPublisher.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final ObsRabbitPublisher rabbitPublisher;
    private final OrderOutboxMapper outboxMapper;
    private final SellerGrpcClient sellerGrpcClient;
    private final BuyerGrpcClient buyerGrpcClient;

    public OrderOutboxPublisher(ObsRabbitPublisher rabbitPublisher,
                                OrderOutboxMapper outboxMapper,
                                SellerGrpcClient sellerGrpcClient,
                                BuyerGrpcClient buyerGrpcClient) {
        this.rabbitPublisher = rabbitPublisher;
        this.outboxMapper = outboxMapper;
        this.sellerGrpcClient = sellerGrpcClient;
        this.buyerGrpcClient = buyerGrpcClient;
    }

    public boolean publish(OrderOutboxEntity event) {
        try {
            byte[] body = buildBody(event);
            rabbitPublisher.publish(event.getExchange(), event.getRoutingKey(), body, event.getEventType());

            outboxMapper.markSent(event.getId(), DateTimeUtils.nowUtc());

            log.info("OrderOutboxPublisher.publish.success",
                    "事件已派送 id=" + event.getId() + " routing_key=" + event.getRoutingKey(),
                    "orderNo", event.getAggregateId());
            return true;
        } catch (Exception e) {
            log.error("OrderOutboxPublisher.publish.failed",
                    "事件派送失敗 id=" + event.getId() + " routing_key=" + event.getRoutingKey(), e);
            markFailed(event, e.getMessage());
            return false;
        }
    }

    private byte[] buildBody(OrderOutboxEntity event) throws Exception {
        if (OrderEventType.ORDER_PAID.value().equals(event.getEventType())) {
            OrderPaidPayload core = MAPPER.readValue(event.getPayload(), OrderPaidPayload.class);
            return MAPPER.writeValueAsBytes(enrich(core));
        }
        if (OrderEventType.ORDER_CANCELLED.value().equals(event.getEventType())) {
            OrderCancelledPayload core = MAPPER.readValue(event.getPayload(), OrderCancelledPayload.class);
            return MAPPER.writeValueAsBytes(enrichCancelled(core));
        }
        if (OrderEventType.ORDER_COMPLETED.value().equals(event.getEventType())) {
            OrderCompletedPayload core = MAPPER.readValue(event.getPayload(), OrderCompletedPayload.class);
            return MAPPER.writeValueAsBytes(enrichCompleted(core));
        }
        if (OrderEventType.ORDER_DELIVERED.value().equals(event.getEventType())) {
            OrderDeliveredPayload core = MAPPER.readValue(event.getPayload(), OrderDeliveredPayload.class);
            return MAPPER.writeValueAsBytes(enrichDelivered(core));
        }
        return event.getPayload().getBytes(StandardCharsets.UTF_8);
    }

    private OrderDeliveredPayload enrichDelivered(OrderDeliveredPayload core) {
        String notifyBuyerAccountId = resolveOrZero(
                core.buyerId(),
                buyerId -> buyerGrpcClient.resolvePrincipals(List.of(buyerId)).principalOrZero(buyerId, "buyer_id"),
                "OrderOutboxPublisher.enrichDelivered.resolveBuyerFailed",
                "buyer_id -> account_id 解析失敗，買家通知將帶 0，buyerId=");

        return new OrderDeliveredPayload(
                core.eventId(), core.orderNo(), core.buyerId(),
                notifyBuyerAccountId, core.autoCompleteAt());
    }

    private OrderCompletedPayload enrichCompleted(OrderCompletedPayload core) {
        String notifySellerAccountId = resolveOrZero(
                core.storeId(),
                storeId -> sellerGrpcClient.resolvePrincipals(List.of(storeId))
                        .principalOrZero(storeId, "store_id"),
                "OrderOutboxPublisher.enrichCompleted.resolveSellerFailed",
                "store_id -> account_id 解析失敗，商家通知將帶 0，storeId=");

        String notifyBuyerAccountId = resolveOrZero(
                core.buyerId(),
                buyerId -> buyerGrpcClient.resolvePrincipals(List.of(buyerId)).principalOrZero(buyerId, "buyer_id"),
                "OrderOutboxPublisher.enrichCompleted.resolveBuyerFailed",
                "buyer_id -> account_id 解析失敗，買家通知將帶 0，buyerId=");

        return new OrderCompletedPayload(
                core.eventId(), core.orderNo(), core.buyerId(), notifyBuyerAccountId,
                core.storeId(), notifySellerAccountId, core.totalActualAmount(),
                core.confirmType(), core.completedAt());
    }

    private String resolveOrZero(String rawId,
                                 java.util.function.LongFunction<Long> resolver,
                                 String errorEvent,
                                 String errorMessagePrefix) {
        try {
            long id = Long.parseLong(rawId);
            return String.valueOf(resolver.apply(id));
        } catch (Exception e) {
            log.error(errorEvent, errorMessagePrefix + rawId, e);
            return "0";
        }
    }

    private OrderCancelledPayload enrichCancelled(OrderCancelledPayload core) {
        Long storeId = core.storeId();
        Long buyerId = core.buyerId();

        String sellerName = null;
        String sellerAvatarKey = null;
        try {
            SellerMeta meta = sellerGrpcClient.getSellerMeta(storeId);
            sellerName = meta.getSellerName();
            String logoKey = meta.getLogoKey();
            if (logoKey != null && !logoKey.isBlank()) {
                sellerAvatarKey = logoKey;
            }
        } catch (Exception e) {
            log.error("OrderOutboxPublisher.enrichCancelled.sellerFailed",
                    "取賣家資訊失敗，storeId=" + storeId, e);
        }

        Long notifyBuyerAccountId;
        try {
            notifyBuyerAccountId = buyerGrpcClient.resolvePrincipals(List.of(buyerId))
                    .principalOrZero(buyerId, "buyer_id");
        } catch (Exception e) {
            log.error("OrderOutboxPublisher.enrichCancelled.resolveBuyerFailed",
                    "buyer_id -> account_id 解析失敗，買家通知將帶 0，buyerId=" + buyerId, e);
            notifyBuyerAccountId = 0L;
        }

        Long notifySellerAccountId;
        try {
            notifySellerAccountId = sellerGrpcClient.resolvePrincipals(List.of(storeId))
                    .principalOrZero(storeId, "store_id");
        } catch (Exception e) {
            log.error("OrderOutboxPublisher.enrichCancelled.resolveSellerFailed",
                    "store_id -> account_id 解析失敗，商家通知將帶 0，storeId=" + storeId, e);
            notifySellerAccountId = 0L;
        }

        return new OrderCancelledPayload(
                core.eventId(), core.orderNo(), core.stockTxId(), core.items(), core.occurredAt(),
                buyerId, notifyBuyerAccountId, storeId, notifySellerAccountId,
                sellerName, sellerAvatarKey, core.cancelReason());
    }

    private OrderPaidPayload enrich(OrderPaidPayload core) {
        String sellerName = null;
        String sellerAvatar = null;
        try {
            SellerMeta meta = sellerGrpcClient.getSellerMeta(core.storeId());
            sellerName = meta.getSellerName();
            String logoKey = meta.getLogoKey();
            if (logoKey != null && !logoKey.isBlank()) {
                sellerAvatar = logoKey;
            }
        } catch (Exception e) {
            log.error("OrderOutboxPublisher.enrich.sellerFailed",
                    "取賣家資訊失敗，storeId=" + core.storeId(), e);
        }

        String buyerNickname = null;
        String buyerAvatarKey = null;
        try {
            Map<Long, BuyerDisplay> metas = buyerGrpcClient.batchGetBuyerDisplayByBuyerIds(List.of(core.buyerId()));
            BuyerDisplay bm = metas.get(core.buyerId());
            if (bm != null) {
                buyerNickname = bm.getDisplayName();
                buyerAvatarKey = bm.getAvatarKey();
            }
        } catch (Exception e) {
            log.error("OrderOutboxPublisher.enrich.buyerFailed",
                    "取買家資訊失敗，buyerId=" + core.buyerId(), e);
        }

        Long notifyBuyerAccountId;
        try {
            notifyBuyerAccountId = buyerGrpcClient.resolvePrincipals(List.of(core.buyerId()))
                    .principalOrZero(core.buyerId(), "buyer_id");
        } catch (Exception e) {
            log.error("OrderOutboxPublisher.enrich.resolvePrincipalsForNotifyFailed",
                    "buyer_id -> account_id 解析失敗，買家通知將帶 0（notification-service 端 skip），buyerId="
                            + core.buyerId(), e);
            notifyBuyerAccountId = 0L;
        }

        return new OrderPaidPayload(core.orderNo(), core.shippingMethod(), core.occurredAt(),
                core.buyerId(), notifyBuyerAccountId, core.storeId(), core.totalActualAmount(),
                sellerName, sellerAvatar, buyerNickname, buyerAvatarKey,
                core.correlationId(), core.invoiceSnapshotId());
    }

    private void markFailed(OrderOutboxEntity event, String error) {
        int retry = (event.getRetryCount() == null ? 0 : event.getRetryCount()) + 1;
        long delaySec = (long) (5 * Math.pow(3, Math.min(retry - 1, 4)));
        outboxMapper.markFailedGuarded(event.getId(), retry,
                DateTimeUtils.nowUtc().plusSeconds(delaySec));
    }
}
