package io.github.will413028.hawkr.aftersales.mq;

import io.github.will413028.hawkr.aftersales.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.aftersales.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import io.github.will413028.hawkr.common.utils.code.AfterSalePlatformDecisionOutcome;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.ArgumentMatchers.*;
import static org.mockito.Mockito.*;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class AfterSalesEventPublisherImplTest {
    @Mock private ObsRabbitPublisher obsRabbitPublisher;
    @Mock private SellerGrpcClient sellerGrpcClient;
    @Mock private BuyerGrpcClient buyerGrpcClient;

    @Test
    void publishRefundCompleted_realtimeCarriesStoreIdWhileDomainEventCarriesAccountId() throws Exception {
        long storeId = 7001L;
        long resolvedAccountId = 42L;
        assertNotEquals(storeId, resolvedAccountId, "fixture 必須用分岔身分，否則本測試無鑑別力");
        when(sellerGrpcClient.resolveAccountIdForStore(storeId)).thenReturn(resolvedAccountId);

        AfterSalesEventPublisherImpl publisher = new AfterSalesEventPublisherImpl(obsRabbitPublisher, sellerGrpcClient, buyerGrpcClient);
        publisher.publishRefundCompleted("A001", "O100", storeId, 2001L,
                AfterSalePlatformDecisionOutcome.FULL_REFUND, 1000L, "CREDIT_CARD", "TXN001");

        ArgumentCaptor<byte[]> bodyCaptor = ArgumentCaptor.forClass(byte[].class);
        verify(obsRabbitPublisher, times(2)).publish(anyString(), anyString(), bodyCaptor.capture(), anyString());

        String json = new String(bodyCaptor.getAllValues().get(1));
        assertTrue(json.contains("\"sellerId\":" + storeId),
                "realtime payload 的 sellerId 必須是 store_id(" + storeId + ")——gateway 的訂閱 topic 用 current store_id 建：" + json);
        assertFalse(json.contains("\"sellerId\":" + resolvedAccountId),
                "反解析成 login account_id(" + resolvedAccountId + ") 會讓事件落在沒有人訂閱的 topic 上：" + json);

        String domainEventJson = new String(bodyCaptor.getAllValues().get(0));
        assertTrue(domainEventJson.contains("\"store_id\":\"" + storeId + "\""),
                "domain event payload 必須額外帶未反解的 store_id(" + storeId + ")：" + domainEventJson);
    }

    @Test
    void publishRefundCompleted_realtimeStillPublishedWhenPrincipalResolutionFails() {
        long storeId = 7001L;
        when(sellerGrpcClient.resolveAccountIdForStore(storeId)).thenReturn(null);

        AfterSalesEventPublisherImpl publisher = new AfterSalesEventPublisherImpl(obsRabbitPublisher, sellerGrpcClient, buyerGrpcClient);
        publisher.publishRefundCompleted("A001", "O100", storeId, 2001L,
                AfterSalePlatformDecisionOutcome.FULL_REFUND, 1000L, "CREDIT_CARD", "TXN001");

        ArgumentCaptor<byte[]> bodyCaptor = ArgumentCaptor.forClass(byte[].class);
        verify(obsRabbitPublisher, times(2)).publish(anyString(), anyString(), bodyCaptor.capture(), anyString());
        String realtimeJson = new String(bodyCaptor.getAllValues().get(1));
        assertTrue(realtimeJson.contains("\"sellerId\":" + storeId),
                "realtime 仍以 store_id 發出，與身分反解是否成功無關：" + realtimeJson);
    }

    @Test
    void publishCaseTransitionWithContext_resolvesStoreIdToAccountIdInDomainEventPayload() throws Exception {
        long storeId = 7001L;
        long resolvedAccountId = 42L;
        when(sellerGrpcClient.resolveAccountIdForStore(storeId)).thenReturn(resolvedAccountId);

        AfterSalesEventPublisherImpl publisher = new AfterSalesEventPublisherImpl(obsRabbitPublisher, sellerGrpcClient, buyerGrpcClient);
        publisher.publishCaseTransitionWithContext("aftersales.case.some_transition", "some.event.type",
                "A001", "O100", 2001L, storeId, "buyer", null);

        ArgumentCaptor<byte[]> bodyCaptor = ArgumentCaptor.forClass(byte[].class);
        verify(obsRabbitPublisher, times(2)).publish(anyString(), anyString(), bodyCaptor.capture(), anyString());

        byte[] domainEventBody = bodyCaptor.getAllValues().get(0);
        String json = new String(domainEventBody);
        assertTrue(json.contains("\"seller_account_id\":\"" + resolvedAccountId + "\""),
                "domain event payload 的 seller_account_id 必須是反解後的 account_id(" + resolvedAccountId + ")，不是 store_id(" + storeId + ")：" + json);
        assertFalse(json.contains("\"seller_account_id\":\"" + storeId + "\""),
                "domain event payload 不應直接帶未反解的 store_id：" + json);
        assertTrue(json.contains("\"store_id\":\"" + storeId + "\""),
                "domain event payload 必須額外帶未反解的 store_id(" + storeId + ")：" + json);
    }
}
