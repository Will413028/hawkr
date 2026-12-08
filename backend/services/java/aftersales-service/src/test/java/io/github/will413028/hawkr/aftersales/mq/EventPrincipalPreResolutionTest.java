package io.github.will413028.hawkr.aftersales.mq;

import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.aftersales.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.aftersales.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.aftersales.service.EventPrincipals;
import io.github.will413028.hawkr.aftersales.service.PrincipalResolutionFailedException;
import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.Map;
import java.util.Set;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

class EventPrincipalPreResolutionTest {
    private ObsRabbitPublisher obsRabbitPublisher;
    private SellerGrpcClient sellerGrpcClient;
    private BuyerGrpcClient buyerGrpcClient;
    private AfterSalesEventPublisherImpl publisher;

    private static final long STORE_ID = 7001L;
    private static final long BUYER_ID = 9001L;
    private static final EventPrincipals PRINCIPALS = new EventPrincipals(42L, 55L);

    @BeforeEach
    void setUp() {
        obsRabbitPublisher = mock(ObsRabbitPublisher.class);
        sellerGrpcClient = mock(SellerGrpcClient.class);
        buyerGrpcClient = mock(BuyerGrpcClient.class);
        publisher = new AfterSalesEventPublisherImpl(obsRabbitPublisher, sellerGrpcClient, buyerGrpcClient);
    }

    @Test
    @DisplayName("B2 tryPublishCaseAutoRejected(principals)：tx 內零身分反解 gRPC，payload 用預解值")
    void tryPublishCaseAutoRejected_doesNotCallGrpcInsideTx() throws Exception {
        publisher.tryPublishCaseAutoRejected("A001", "O100", BUYER_ID, STORE_ID, 48, PRINCIPALS);

        verifyNoInteractions(sellerGrpcClient, buyerGrpcClient);
        Map<?, ?> payload = capturePayload("aftersales.case.auto_rejected");
        assertEquals("42", payload.get("seller_account_id"));
        assertEquals("55", payload.get("notify_buyer_account_id"));
    }

    @Test
    @DisplayName("B3 tryPublishCaseAutoEscalated(principals)：tx 內零身分反解 gRPC，payload 用預解值")
    void tryPublishCaseAutoEscalated_doesNotCallGrpcInsideTx() throws Exception {
        publisher.tryPublishCaseAutoEscalated("A001", "O100", BUYER_ID, STORE_ID, 48, PRINCIPALS);

        verifyNoInteractions(sellerGrpcClient, buyerGrpcClient);
        Map<?, ?> payload = capturePayload("aftersales.case.auto_escalated");
        assertEquals("42", payload.get("seller_account_id"));
        assertEquals("55", payload.get("notify_buyer_account_id"));
    }

    @Test
    @DisplayName("B1 tryPublishCaseTransitionWithContext(principals)：tx 內零身分反解 gRPC，payload 用預解值")
    void tryPublishCaseTransition_doesNotCallGrpcInsideTx() throws Exception {
        publisher.tryPublishCaseTransitionWithContext(
                "aftersales.case.auto_completed_return_pending_timeout",
                "CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT",
                "A001", "O100", BUYER_ID, STORE_ID, "system", Map.of(), PRINCIPALS);

        verifyNoInteractions(sellerGrpcClient, buyerGrpcClient);
        Map<?, ?> payload = capturePayload("aftersales.case.auto_completed_return_pending_timeout");
        assertEquals("42", payload.get("seller_account_id"));
        assertEquals("55", payload.get("notify_buyer_account_id"));
    }

    @Test
    @DisplayName("resolveEventPrincipals：seller 反解失敗 → 拋，不降級")
    void resolveEventPrincipals_sellerFailure_throws() {
        when(sellerGrpcClient.resolveAccountIdForStore(STORE_ID)).thenReturn(null);

        assertThrows(PrincipalResolutionFailedException.class,
                () -> publisher.resolveEventPrincipals(STORE_ID, BUYER_ID));
    }

    @Test
    @DisplayName("resolveEventPrincipals：buyer 反解失敗 → 拋，不退回 0L")
    void resolveEventPrincipals_buyerFailure_throws() {
        when(sellerGrpcClient.resolveAccountIdForStore(STORE_ID)).thenReturn(42L);
        when(buyerGrpcClient.resolvePrincipals(java.util.List.of(BUYER_ID)))
                .thenThrow(new RuntimeException("buyer-service unavailable"));

        assertThrows(PrincipalResolutionFailedException.class,
                () -> publisher.resolveEventPrincipals(STORE_ID, BUYER_ID));
    }

    @Test
    @DisplayName("resolveEventPrincipals：兩側都成功 → 回反解後的值（非原始 store_id／buyer_id）")
    void resolveEventPrincipals_happyPath() {
        when(sellerGrpcClient.resolveAccountIdForStore(STORE_ID)).thenReturn(42L);
        when(buyerGrpcClient.resolvePrincipals(java.util.List.of(BUYER_ID)))
                .thenReturn(new PrincipalResolution(Map.of(BUYER_ID, 55L), Set.of()));

        EventPrincipals p = publisher.resolveEventPrincipals(STORE_ID, BUYER_ID);

        assertEquals(42L, p.sellerAccountId());
        assertEquals(55L, p.notifyBuyerAccountId());
    }

    private Map<?, ?> capturePayload(String routingKey) throws Exception {
        ArgumentCaptor<byte[]> bodyCaptor = ArgumentCaptor.forClass(byte[].class);
        verify(obsRabbitPublisher).publish(any(), eq(routingKey), bodyCaptor.capture(), any());
        return new ObjectMapper().readValue(bodyCaptor.getValue(), Map.class);
    }
}
