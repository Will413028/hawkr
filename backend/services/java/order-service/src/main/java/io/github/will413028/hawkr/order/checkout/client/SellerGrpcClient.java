package io.github.will413028.hawkr.order.checkout.client;

import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.seller.grpc.BatchGetSellerMetaRequest;
import io.github.will413028.hawkr.seller.grpc.BatchGetSellerMetaResponse;
import io.github.will413028.hawkr.seller.grpc.ResolvePrincipalsRequest;
import io.github.will413028.hawkr.seller.grpc.ResolvePrincipalsResponse;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import io.github.will413028.hawkr.seller.grpc.SellerServiceGrpc;
import io.grpc.Status;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;

@Component
public class SellerGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(SellerGrpcClient.class);

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final SellerServiceGrpc.SellerServiceBlockingStub sellerStub;

    public SellerGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.sellerStub = grpcStubFactory.blocking("seller", SellerServiceGrpc::newBlockingStub);
    }

    public SellerMeta getSellerMeta(long storeId) {
        log.info("SellerGrpcClient.getSellerMeta.start", "取得賣家元資料",
                "storeId", String.valueOf(storeId));

        BatchGetSellerMetaRequest request = BatchGetSellerMetaRequest.newBuilder()
                .addAllStoreIds(List.of(storeId))
                .build();

        BatchGetSellerMetaResponse response = sellerStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .batchGetSellerMeta(request);

        SellerMeta meta = response.getSellersMap().get(storeId);
        if (meta == null) {
            throw new OrderBusinessException(GrpcResponseCode.NOT_FOUND,
                    "查無賣家元資料，storeId=" + storeId);
        }

        log.info("SellerGrpcClient.getSellerMeta.done", "取得賣家元資料完成",
                "storeId", String.valueOf(storeId));
        return meta;
    }

    public Map<Long, SellerMeta> batchGetSellerMeta(List<Long> storeIds) {
        log.info("SellerGrpcClient.batchGetSellerMeta.start",
                "批量查詢賣家資訊", "count", String.valueOf(storeIds.size()));
        BatchGetSellerMetaRequest request = BatchGetSellerMetaRequest.newBuilder()
                .addAllStoreIds(storeIds)
                .build();
        BatchGetSellerMetaResponse response = sellerStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .batchGetSellerMeta(request);
        log.info("SellerGrpcClient.batchGetSellerMeta.done",
                "賣家資訊回應 code=" + response.getCode(), "resultCount", String.valueOf(response.getSellersCount()));
        return response.getSellersMap();
    }

    public PrincipalResolution resolvePrincipals(List<Long> storeIds) {
        if (storeIds.isEmpty()) {
            return PrincipalResolution.empty();
        }
        ResolvePrincipalsRequest request = ResolvePrincipalsRequest.newBuilder()
                .addAllIds(storeIds)
                .build();
        ResolvePrincipalsResponse response = sellerStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .resolvePrincipals(request);
        if (response.getCode() != 0) {
            throw Status.INTERNAL.withDescription(response.getMessage()).asRuntimeException();
        }
        return PrincipalResolution.of(response.getPrincipalsMap(), response.getUnresolvedIdsList());
    }
}
