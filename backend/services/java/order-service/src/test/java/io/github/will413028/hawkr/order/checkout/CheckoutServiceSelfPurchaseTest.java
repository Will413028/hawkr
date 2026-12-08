package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.order.TestIds;
import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.checkout.CheckoutValidator.ResolvedItem;
import io.github.will413028.hawkr.order.checkout.CheckoutValidator.SkuShippingOption;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.grpc.Status;
import io.grpc.StatusRuntimeException;
import org.junit.jupiter.api.Test;
import org.mockito.Mockito;

import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThatThrownBy;

class CheckoutServiceSelfPurchaseTest {
    private ResolvedItem item(long skuId, long storeId) {
        return new ResolvedItem(
                TestIds.id(skuId), "sku-" + skuId, 1, 100L, 100L, 999L,
                storeId, TestIds.id(skuId + 1000), "product-" + skuId,
                List.of(new SkuShippingOption("3201")),
                "img", true);
    }

    @Test
    void grandfathered_differentSellerAndBuyer_allowed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(200L))).thenReturn(PrincipalResolution.allResolved(Map.of(200L, 200L)));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(100L, 100L));

        service.enforceNoSelfPurchaseForTest(100L, List.of(item(1L, 200L)));
    }

    @Test
    void grandfathered_sameIdBothSides_blocked() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(100L))).thenReturn(PrincipalResolution.allResolved(Map.of(100L, 100L)));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(100L, 100L));

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(100L, List.of(item(1L, 100L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    @Test
    void diverged_storeIdResolvesToBuyerPrincipal_stillBlocked() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(999L))).thenReturn(PrincipalResolution.allResolved(Map.of(999L, 42L)));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(42L, 42L));

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(42L, List.of(item(1L, 999L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    @Test
    void rekeyedBuyer_resolvesToSellerPrincipal_blocked() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(999L)))
                .thenReturn(PrincipalResolution.allResolved(Map.of(999L, 42L)));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(7001L, 42L));

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(7001L, List.of(item(1L, 999L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    @Test
    void rekeyedBuyer_differentPrincipal_allowed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(999L)))
                .thenReturn(PrincipalResolution.allResolved(Map.of(999L, 42L)));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(7001L, 43L));

        service.enforceNoSelfPurchaseForTest(7001L, List.of(item(1L, 999L)));
    }

    @Test
    void resolvePrincipalsRpcFails_throwsServiceUnavailable_failClosed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(Mockito.anyList()))
                .thenThrow(new StatusRuntimeException(Status.UNAVAILABLE));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(100L, 100L));

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(100L, List.of(item(1L, 200L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    @Test
    void buyerResolvePrincipalsRpcFails_throwsServiceUnavailable_failClosed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(200L)))
                .thenReturn(PrincipalResolution.allResolved(Map.of(200L, 200L)));
        BuyerGrpcClient buyerGrpcClient = Mockito.mock(BuyerGrpcClient.class);
        Mockito.when(buyerGrpcClient.resolvePrincipals(Mockito.anyList()))
                .thenThrow(new StatusRuntimeException(Status.UNAVAILABLE));
        CheckoutService service = newService(sellerGrpcClient, buyerGrpcClient);

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(100L, List.of(item(1L, 200L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    @Test
    void storeUnresolved_failsClosed_notSilentlyAllowed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(999L)))
                .thenReturn(PrincipalResolution.of(Map.of(999L, 999L), List.of(999L)));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(42L, 42L));

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(42L, List.of(item(1L, 999L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    @Test
    void oneOfManyStoresUnresolved_failsClosedForWholeCheckout() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(200L, 999L)))
                .thenReturn(PrincipalResolution.of(Map.of(200L, 200L, 999L, 999L), List.of(999L)));
        CheckoutService service = newService(sellerGrpcClient, buyerResolving(42L, 42L));

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(
                42L, List.of(item(1L, 200L), item(2L, 999L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    @Test
    void buyerUnresolved_failsClosed_notSilentlyAllowed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.resolvePrincipals(List.of(200L)))
                .thenReturn(PrincipalResolution.allResolved(Map.of(200L, 200L)));
        BuyerGrpcClient buyerGrpcClient = Mockito.mock(BuyerGrpcClient.class);
        Mockito.when(buyerGrpcClient.resolvePrincipals(List.of(7001L)))
                .thenReturn(PrincipalResolution.of(Map.of(7001L, 7001L), List.of(7001L)));
        CheckoutService service = newService(sellerGrpcClient, buyerGrpcClient);

        assertThatThrownBy(() -> service.enforceNoSelfPurchaseForTest(7001L, List.of(item(1L, 200L))))
                .isInstanceOf(OrderBusinessException.class);
    }

    private BuyerGrpcClient buyerResolving(long buyerId, long principal) {
        BuyerGrpcClient buyerGrpcClient = Mockito.mock(BuyerGrpcClient.class);
        Mockito.when(buyerGrpcClient.resolvePrincipals(List.of(buyerId)))
                .thenReturn(PrincipalResolution.allResolved(Map.of(buyerId, principal)));
        return buyerGrpcClient;
    }

    private CheckoutService newService(SellerGrpcClient sellerGrpcClient, BuyerGrpcClient buyerGrpcClient) {
        return new CheckoutService(null, sellerGrpcClient, buyerGrpcClient, null, null, null, null, new OrderPolicyResolver(), null, null, null);
    }
}
