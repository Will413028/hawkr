package io.github.will413028.hawkr.cart.grpc.client;

import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.seller.grpc.BatchGetSellerMetaRequest;
import io.github.will413028.hawkr.seller.grpc.BatchGetSellerMetaResponse;
import io.github.will413028.hawkr.seller.grpc.ResolvePrincipalsRequest;
import io.github.will413028.hawkr.seller.grpc.ResolvePrincipalsResponse;
import io.github.will413028.hawkr.seller.grpc.SellerServiceGrpc;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import io.grpc.Status;
import org.springframework.stereotype.Component;

import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;

@Component
public class SellerGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(SellerGrpcClient.class);

    private static final int MAX_ATTEMPTS = 2;
    private static final long CALL_DEADLINE_SECONDS = 2L;

    private final GrpcStubFactory grpcStubFactory;

    public SellerGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    public Map<Long, SellerMeta> batchGetSellerMeta(List<Long> storeIds) {
        if (storeIds == null || storeIds.isEmpty()) {
            return Collections.emptyMap();
        }

        var request = BatchGetSellerMetaRequest.newBuilder()
                .addAllStoreIds(storeIds)
                .build();

        Exception lastFailure = null;
        for (int attempt = 1; attempt <= MAX_ATTEMPTS; attempt++) {
            try {
                var stub = grpcStubFactory.blocking("seller", SellerServiceGrpc::newBlockingStub)
                        .withDeadlineAfter(CALL_DEADLINE_SECONDS, TimeUnit.SECONDS);

                log.info("SellerGrpcClient.batchGetSellerMeta.call",
                        "呼叫 Seller Service attempt=" + attempt, "count", String.valueOf(storeIds.size()));

                BatchGetSellerMetaResponse response = stub.batchGetSellerMeta(request);
                if (response.getCode() != GrpcResponseCode.SUCCESS.code()) {
                    throw Status.INTERNAL
                            .withDescription("BatchGetSellerMeta code=" + response.getCode()
                                    + " message=" + response.getMessage())
                            .asRuntimeException();
                }
                return response.getSellersMap();
            } catch (Exception e) {
                lastFailure = e;
                log.error("SellerGrpcClient.batchGetSellerMeta.attemptFail",
                        "Seller Service 呼叫失敗 attempt=" + attempt + "/" + MAX_ATTEMPTS, e);
            }
        }

        log.error("SellerGrpcClient.batchGetSellerMeta.degraded",
                "重試後仍失敗，降級為空；store_code 等賣家欄位將缺值 storeIds=" + storeIds, lastFailure);
        return Collections.emptyMap();
    }

    public static final long PRINCIPAL_RESOLVE_DEADLINE_SEC = 5L;

    public PrincipalResolution resolvePrincipals(List<Long> storeIds) {
        if (storeIds == null || storeIds.isEmpty()) {
            return PrincipalResolution.empty();
        }
        var stub = grpcStubFactory.blocking("seller", SellerServiceGrpc::newBlockingStub);
        var request = ResolvePrincipalsRequest.newBuilder()
                .addAllIds(storeIds)
                .build();
        ResolvePrincipalsResponse response = stub
                .withDeadlineAfter(PRINCIPAL_RESOLVE_DEADLINE_SEC, TimeUnit.SECONDS)
                .resolvePrincipals(request);
        if (response.getCode() != 0) {
            throw Status.INTERNAL.withDescription(response.getMessage()).asRuntimeException();
        }
        return PrincipalResolution.of(response.getPrincipalsMap(), response.getUnresolvedIdsList());
    }
}
