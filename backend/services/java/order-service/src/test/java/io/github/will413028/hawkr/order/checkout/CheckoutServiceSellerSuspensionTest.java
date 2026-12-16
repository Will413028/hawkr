package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import io.grpc.Status;
import io.grpc.StatusRuntimeException;
import org.junit.jupiter.api.Test;
import org.mockito.Mockito;

import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class CheckoutServiceSellerSuspensionTest {
    private static final long STORE_ID = 200L;

    @Test
    void suspendedSeller_canAcceptOrdersFalse_throws9241() {
        CheckoutService service = newServiceWithSellerClient(Mockito.mock(SellerGrpcClient.class));
        SellerMeta suspended = SellerMeta.newBuilder().setCanAcceptOrders(false).build();

        assertThatThrownBy(() -> service.requireSellerAcceptingOrdersForTest(suspended))
                .isInstanceOf(OrderBusinessException.class)
                .satisfies(e -> {
                    OrderBusinessException biz = (OrderBusinessException) e;
                    org.assertj.core.api.Assertions.assertThat(biz.code()).isEqualTo(9241);
                });
    }

    @Test
    void activeSeller_canAcceptOrdersTrue_allowed() {
        CheckoutService service = newServiceWithSellerClient(Mockito.mock(SellerGrpcClient.class));
        SellerMeta active = SellerMeta.newBuilder().setCanAcceptOrders(true).build();

        assertThatCode(() -> service.requireSellerAcceptingOrdersForTest(active))
                .doesNotThrowAnyException();
    }

    @Test
    void canManageProductsButNotAcceptOrders_throws9241() {
        CheckoutService service = newServiceWithSellerClient(Mockito.mock(SellerGrpcClient.class));
        SellerMeta notYetExposable = SellerMeta.newBuilder().setCanManageProducts(true).setCanAcceptOrders(false).build();

        assertThatThrownBy(() -> service.requireSellerAcceptingOrdersForTest(notYetExposable))
                .isInstanceOf(OrderBusinessException.class)
                .satisfies(e -> org.assertj.core.api.Assertions.assertThat(((OrderBusinessException) e).code()).isEqualTo(9241));
    }

    @Test
    void sellerMetaQueryFails_exceptionPropagates_failClosed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.getSellerMeta(STORE_ID))
                .thenThrow(new StatusRuntimeException(Status.UNAVAILABLE));
        CheckoutService service = newServiceWithSellerClient(sellerGrpcClient);

        assertThatThrownBy(() -> service.requireSellerAcceptingOrdersByStoreIdForTest(STORE_ID))
                .isInstanceOf(StatusRuntimeException.class);
    }

    @Test
    void sellerMetaNotFound_exceptionPropagates_failClosed() {
        SellerGrpcClient sellerGrpcClient = Mockito.mock(SellerGrpcClient.class);
        Mockito.when(sellerGrpcClient.getSellerMeta(STORE_ID))
                .thenThrow(new OrderBusinessException(io.github.will413028.hawkr.common.utils.code.GrpcResponseCode.NOT_FOUND));
        CheckoutService service = newServiceWithSellerClient(sellerGrpcClient);

        assertThatThrownBy(() -> service.requireSellerAcceptingOrdersByStoreIdForTest(STORE_ID))
                .isInstanceOf(OrderBusinessException.class);
    }

    private CheckoutService newServiceWithSellerClient(SellerGrpcClient sellerGrpcClient) {
        return new CheckoutService(null, sellerGrpcClient, null, null, null, null, null, new OrderPolicyResolver(), null, null, null);
    }
}
