package io.github.will413028.hawkr.order.grpc.client;

import io.github.will413028.hawkr.cart.grpc.CartServiceGrpc;
import io.github.will413028.hawkr.cart.grpc.CheckoutLockRequest;
import io.github.will413028.hawkr.cart.grpc.CheckoutUnlockRequest;
import io.github.will413028.hawkr.cart.grpc.RemoveItemsByCheckoutIdRequest;
import io.github.will413028.hawkr.common.grpc.GrpcAuthContext;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.grpc.Context;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.function.Supplier;
import java.util.concurrent.TimeUnit;

@Component
public class CartGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(CartGrpcClient.class);

    public static final long INTERNAL_DEADLINE_SEC = 10L;

    private final GrpcStubFactory grpcStubFactory;

    public CartGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    private CartServiceGrpc.CartServiceBlockingStub stub() {
        return grpcStubFactory.blocking("cart", CartServiceGrpc::newBlockingStub)
                .withDeadlineAfter(INTERNAL_DEADLINE_SEC, TimeUnit.SECONDS);
    }

    public int checkoutLock(long buyerId, String checkoutId, List<String> skuIds) {
        var request = CheckoutLockRequest.newBuilder()
                .setCheckoutId(checkoutId)
                .addAllSkuIds(skuIds)
                .build();

        log.info("CartGrpcClient.checkoutLock.call", "結帳鎖定", "checkoutId", checkoutId);
        var response = callAsAccount(buyerId, () -> stub().checkoutLock(request));
        log.info("CartGrpcClient.checkoutLock.done", "結帳鎖定完成", "code", String.valueOf(response.getCode()));
        return response.getCode();
    }

    public void checkoutUnlock(long buyerId, String checkoutId) {
        try {
            var request = CheckoutUnlockRequest.newBuilder()
                    .setCheckoutId(checkoutId)
                    .build();

            log.info("CartGrpcClient.checkoutUnlock.call", "解除鎖定", "checkoutId", checkoutId);
            callAsAccount(buyerId, () -> stub().checkoutUnlock(request));
        } catch (Exception e) {
            log.error("CartGrpcClient.checkoutUnlock.fail", "解鎖失敗，將由背景排程自動處理", e);
        }
    }

    public void removeItemsByCheckoutId(long buyerId, String checkoutId) {
        try {
            var request = RemoveItemsByCheckoutIdRequest.newBuilder()
                    .setCheckoutId(checkoutId)
                    .build();

            log.info("CartGrpcClient.removeItems.call", "清理購物車", "checkoutId", checkoutId);
            callAsAccount(buyerId, () -> stub().removeItemsByCheckoutId(request));
        } catch (Exception e) {
            log.error("CartGrpcClient.removeItems.fail", "購物車清理失敗", e);
        }
    }

    private <T> T callAsAccount(long buyerId, Supplier<T> call) {
        Context ctx = Context.current().withValue(GrpcAuthContext.ACCOUNT_ID, buyerId);
        Context previous = ctx.attach();
        try {
            return call.get();
        } finally {
            ctx.detach(previous);
        }
    }
}
