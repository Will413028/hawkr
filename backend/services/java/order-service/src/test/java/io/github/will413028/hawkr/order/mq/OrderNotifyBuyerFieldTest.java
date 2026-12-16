package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import io.github.will413028.hawkr.common.utils.code.OrderEventType;
import io.github.will413028.hawkr.common.utils.code.OutboxEventStatus;
import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.entity.OrderOutboxEntity;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.order.mq.dto.OrderDeliveredPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderPaidPayload;
import io.github.will413028.hawkr.order.repository.OrderOutboxMapper;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class OrderNotifyBuyerFieldTest {

    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Test
    @DisplayName("OrderOutboxPublisher dispatch enrich: order.paid buyer_id(3001)->login(55) resolves "
            + "into notify_buyer_account_id, buyerId stays raw (discriminating)")
    void enrichOrderPaid_resolvesNotifyBuyerAccountId() throws Exception {
        long buyerId = 3001L;
        long resolvedBuyer = 55L;
        long storeId = 7001L;

        OrderPaidPayload core = new OrderPaidPayload(
                "ORD1", "HOME_DELIVERY", "2026-08-01T00:00:00Z",
                buyerId, null, storeId, 1000L,
                null, null, null, null,
                "corr-notify-test", "9001");
        String coreJson = MAPPER.writeValueAsString(core);

        OrderOutboxEntity event = new OrderOutboxEntity();
        event.setId(1L);
        event.setAggregateId("ORD1");
        event.setEventType(OrderEventType.ORDER_PAID.value());
        event.setExchange(MqConstants.EXCHANGE_ORDER);
        event.setRoutingKey(MqConstants.ROUTING_KEY_ORDER_PAID);
        event.setStatus(OutboxEventStatus.PENDING.value());
        event.setRetryCount(0);
        event.setPayload(coreJson);

        ObsRabbitPublisher rabbitPublisher = mock(ObsRabbitPublisher.class);
        OrderOutboxMapper outboxMapper = mock(OrderOutboxMapper.class);
        SellerGrpcClient sellerGrpcClient = mock(SellerGrpcClient.class);
        BuyerGrpcClient buyerGrpcClient = mock(BuyerGrpcClient.class);

        when(sellerGrpcClient.getSellerMeta(storeId)).thenThrow(new RuntimeException("meta unavailable"));
        when(buyerGrpcClient.batchGetBuyerDisplayByBuyerIds(List.of(buyerId)))
                .thenThrow(new RuntimeException("meta unavailable"));
        when(buyerGrpcClient.resolvePrincipals(List.of(buyerId))).thenReturn(PrincipalResolution.allResolved(Map.of(buyerId, resolvedBuyer)));

        OrderOutboxPublisher publisher = new OrderOutboxPublisher(
                rabbitPublisher, outboxMapper, sellerGrpcClient, buyerGrpcClient);

        boolean ok = publisher.publish(event);
        assertTrue(ok, "publish should succeed");

        ArgumentCaptor<byte[]> bodyCaptor = ArgumentCaptor.forClass(byte[].class);
        verify(rabbitPublisher).publish(eq(MqConstants.EXCHANGE_ORDER), eq(MqConstants.ROUTING_KEY_ORDER_PAID),
                bodyCaptor.capture(), eq(OrderEventType.ORDER_PAID.value()));

        OrderPaidPayload sent = MAPPER.readValue(bodyCaptor.getValue(), OrderPaidPayload.class);
        assertEquals(buyerId, sent.buyerId(),
                "buyerId must stay raw buyer_id (3001)");
        assertEquals(resolvedBuyer, sent.notifyBuyerAccountId(),
                "notifyBuyerAccountId must be resolved login account_id (55), not the raw buyer_id echoed back");
    }


}
