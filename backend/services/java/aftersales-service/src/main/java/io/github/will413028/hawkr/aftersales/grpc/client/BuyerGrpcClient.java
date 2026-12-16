package io.github.will413028.hawkr.aftersales.grpc.client;

import io.github.will413028.hawkr.buyer.grpc.BatchGetBuyerDisplayByBuyerIDsRequest;
import io.github.will413028.hawkr.buyer.grpc.BatchGetBuyerDisplayByBuyerIDsResponse;
import io.github.will413028.hawkr.buyer.grpc.BuyerDisplay;
import io.github.will413028.hawkr.buyer.grpc.BuyerServiceGrpc;
import io.github.will413028.hawkr.buyer.grpc.ResolvePrincipalsRequest;
import io.github.will413028.hawkr.buyer.grpc.ResolvePrincipalsResponse;
import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.grpc.Status;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;

@Component
public class BuyerGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(BuyerGrpcClient.class);

    public static final long PRINCIPAL_RESOLVE_DEADLINE_SEC =
            SellerGrpcClient.PRINCIPAL_RESOLVE_DEADLINE_SEC;

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final BuyerServiceGrpc.BuyerServiceBlockingStub buyerStub;

    public BuyerGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.buyerStub = grpcStubFactory.blocking("buyer", BuyerServiceGrpc::newBlockingStub);
    }

    public Map<Long, BuyerDisplay> batchGetBuyerDisplayByBuyerIds(List<Long> buyerIds) {
        log.info("BuyerGrpcClient.batchGetBuyerDisplayByBuyerIds.start",
                "批量查詢買家資訊(PK)", "count", String.valueOf(buyerIds.size()));
        BatchGetBuyerDisplayByBuyerIDsRequest request = BatchGetBuyerDisplayByBuyerIDsRequest.newBuilder()
                .addAllBuyerIds(buyerIds)
                .build();
        BatchGetBuyerDisplayByBuyerIDsResponse response = buyerStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .batchGetBuyerDisplayByBuyerIDs(request);
        log.info("BuyerGrpcClient.batchGetBuyerDisplayByBuyerIds.done",
                "買家資訊回應 code=" + response.getCode(),
                "resultCount", String.valueOf(response.getBuyersCount()));
        return response.getBuyersMap();
    }

    public PrincipalResolution resolvePrincipals(List<Long> buyerIds) {
        if (buyerIds.isEmpty()) {
            return PrincipalResolution.empty();
        }
        ResolvePrincipalsRequest request = ResolvePrincipalsRequest.newBuilder()
                .addAllIds(buyerIds)
                .build();
        ResolvePrincipalsResponse response = buyerStub
                .withDeadlineAfter(PRINCIPAL_RESOLVE_DEADLINE_SEC, TimeUnit.SECONDS)
                .resolvePrincipals(request);
        if (response.getCode() != 0) {
            throw Status.INTERNAL.withDescription(response.getMessage()).asRuntimeException();
        }
        return PrincipalResolution.of(response.getPrincipalsMap(), response.getUnresolvedIdsList());
    }
}
