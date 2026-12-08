package io.github.will413028.hawkr.product.grpc.client;

import io.github.will413028.hawkr.buyer.grpc.BuyerServiceGrpc;
import io.github.will413028.hawkr.buyer.grpc.ListFavoritedProductIdsRequest;
import io.github.will413028.hawkr.buyer.grpc.ListFavoritedProductIdsResponse;
import io.github.will413028.hawkr.buyer.grpc.ListSubscribedSellerIdsRequest;
import io.github.will413028.hawkr.buyer.grpc.ListSubscribedSellerIdsResponse;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.concurrent.TimeUnit;
import java.util.stream.Collectors;

@Component
public class BuyerGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(BuyerGrpcClient.class);
    private static final String BUYER_TARGET = "buyer";

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final GrpcStubFactory grpcStubFactory;

    public BuyerGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    public List<Long> listFavoritedProductIds(long buyerId) {
        if (buyerId <= 0) {
            throw new IllegalArgumentException("buyerId must be > 0");
        }
        try {
            var stub = grpcStubFactory.blocking(BUYER_TARGET, BuyerServiceGrpc::newBlockingStub);
            var request = ListFavoritedProductIdsRequest.newBuilder()
                    .setBuyerId(buyerId)
                    .build();
            ListFavoritedProductIdsResponse response = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .listFavoritedProductIds(request);
            if (response.getCode() != 0) {
                log.warn("BuyerGrpcClient.listFavoritedProductIds.envelopeError",
                        "buyer 回 code=" + response.getCode() + ", msg=" + response.getMessage(),
                        "buyer_id", String.valueOf(buyerId));
                throw new BuyerServiceUnavailableException(
                        "buyer envelope code " + response.getCode() + ": " + response.getMessage());
            }
            return response.getProductIdsList();
        } catch (BuyerServiceUnavailableException e) {
            throw e;
        } catch (Exception e) {
            log.error("BuyerGrpcClient.listFavoritedProductIds.fail",
                    "Buyer Service 呼叫失敗: " + e.getClass().getName() + ": " + e.getMessage(),
                    e);
            throw new BuyerServiceUnavailableException(
                    "buyer service unavailable: " + e.getMessage(), e);
        }
    }

    public List<Long> listSubscribedSellerIds(long buyerId) {
        if (buyerId <= 0) {
            throw new IllegalArgumentException("buyerId must be > 0");
        }
        try {
            var stub = grpcStubFactory.blocking(BUYER_TARGET, BuyerServiceGrpc::newBlockingStub);
            var request = ListSubscribedSellerIdsRequest.newBuilder()
                    .setBuyerId(buyerId)
                    .build();
            ListSubscribedSellerIdsResponse response = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .listSubscribedSellerIds(request);
            if (response.getCode() != 0) {
                log.warn("BuyerGrpcClient.listSubscribedSellerIds.envelopeError",
                        "buyer 回 code=" + response.getCode() + ", msg=" + response.getMessage(),
                        "buyer_id", String.valueOf(buyerId));
                throw new BuyerServiceUnavailableException(
                        "buyer envelope code " + response.getCode() + ": " + response.getMessage());
            }
            return response.getStoreIdsList().stream()
                    .map(Long::parseLong)
                    .collect(Collectors.toList());
        } catch (BuyerServiceUnavailableException e) {
            throw e;
        } catch (Exception e) {
            log.error("BuyerGrpcClient.listSubscribedSellerIds.fail",
                    "Buyer Service 呼叫失敗: " + e.getClass().getName() + ": " + e.getMessage(),
                    e);
            throw new BuyerServiceUnavailableException(
                    "buyer service unavailable: " + e.getMessage(), e);
        }
    }

    public static class BuyerServiceUnavailableException extends RuntimeException {
        public BuyerServiceUnavailableException(String message) {
            super(message);
        }
        public BuyerServiceUnavailableException(String message, Throwable cause) {
            super(message, cause);
        }
    }
}
