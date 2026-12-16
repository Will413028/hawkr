package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

class OrderEventPublisherSellerOrderUpdatedTest {
    @Test
    @DisplayName("emitSellerOrderUpdated 的 sellerId 是 store_id 本身，不做身分反解析")
    void emitSellerOrderUpdated_publishesStoreIdVerbatim() throws Exception {
        ObsRabbitPublisher rabbitPublisher = mock(ObsRabbitPublisher.class);
        OrderRepository orderRepository = mock(OrderRepository.class);
        long storeId = 2685914682L;
        long loginAccountId = 2600000012L;
        assertNotEquals(storeId, loginAccountId, "fixture 必須用分岔身分，否則本測試無鑑別力");

        OrderEventPublisher publisher = new OrderEventPublisher(rabbitPublisher, orderRepository);

        byte[][] capturedBody = new byte[1][];
        doAnswer(invocation -> {
            capturedBody[0] = invocation.getArgument(2, byte[].class);
            return null;
        }).when(rabbitPublisher).publish(anyString(), anyString(), any(byte[].class), anyString());

        publisher.emitSellerOrderUpdated(storeId, "ORD1", OrderEventPublisher.SRC_SYSTEM, "10", "80");

        verify(rabbitPublisher).publish(anyString(), anyString(), any(byte[].class), anyString());
        JsonNode published = new ObjectMapper().readTree(capturedBody[0]);
        assertEquals(storeId, published.get("sellerId").asLong(),
                "sellerId 必須是 store_id（gateway 的訂閱 topic 用 current store_id 建）");
        assertNotEquals(loginAccountId, published.get("sellerId").asLong(),
                "反解析成 login account_id 會讓事件落在沒有人訂閱的 topic 上");
    }

    @Test
    @DisplayName("storeId 缺失時跳過發布（gateway 無法解析 topic）")
    void emitSellerOrderUpdated_skipsWhenStoreIdMissing() {
        ObsRabbitPublisher rabbitPublisher = mock(ObsRabbitPublisher.class);
        OrderRepository orderRepository = mock(OrderRepository.class);
        OrderEventPublisher publisher = new OrderEventPublisher(rabbitPublisher, orderRepository);

        publisher.emitSellerOrderUpdated(null, "ORD1", OrderEventPublisher.SRC_SYSTEM, "10", "80");
        publisher.emitSellerOrderUpdated(0L, "ORD1", OrderEventPublisher.SRC_SYSTEM, "10", "80");

        verify(rabbitPublisher, never()).publish(anyString(), anyString(), any(byte[].class), anyString());
    }
}
