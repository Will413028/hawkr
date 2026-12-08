package io.github.will413028.hawkr.product.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.seller.grpc.BatchGetSellerMetaRequest;
import io.github.will413028.hawkr.seller.grpc.BatchGetSellerMetaResponse;
import io.github.will413028.hawkr.seller.grpc.ListPublicStoreIDsByCityRequest;
import io.github.will413028.hawkr.seller.grpc.MatchCertificateHolderRequest;
import io.github.will413028.hawkr.seller.grpc.MatchCertificateHolderResponse;
import io.github.will413028.hawkr.seller.grpc.ListPublicStoresByCityRequest;
import io.github.will413028.hawkr.seller.grpc.PublicCityStores;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import io.github.will413028.hawkr.seller.grpc.SellerServiceGrpc;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.TimeUnit;

@Component
public class SellerGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(SellerGrpcClient.class);
    private static final String SELLER_TARGET = "seller";

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final GrpcStubFactory grpcStubFactory;

    public SellerGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    public HolderMatch matchCertificateHolder(long storeId, String holderName) {
        try {
            var stub = grpcStubFactory.blocking(SELLER_TARGET, SellerServiceGrpc::newBlockingStub)
                    .withDeadlineAfter(HOLDER_MATCH_DEADLINE_SEC, TimeUnit.SECONDS);
            MatchCertificateHolderResponse response = stub.matchCertificateHolder(
                    MatchCertificateHolderRequest.newBuilder()
                            .setStoreId(storeId)
                            .setHolderName(holderName == null ? "" : holderName)
                            .build());
            return new HolderMatch(response.getMatched(), response.getHasReference(),
                    response.getMatchedField(), true);
        } catch (Exception e) {
            log.warn("SellerGrpcClient.matchCertificateHolder.fail",
                    "業者名稱歸屬比對失敗，轉人工審核: " + e.getClass().getName() + ": " + e.getMessage(),
                    "store_id", String.valueOf(storeId));
            return HolderMatch.unavailable();
        }
    }

    static final long HOLDER_MATCH_DEADLINE_SEC = 3L;

    public record HolderMatch(boolean matched, boolean hasReference, String matchedField, boolean available) {
        public static HolderMatch unavailable() {
            return new HolderMatch(false, false, "NONE", false);
        }

        public boolean allowsAutoApprove() {
            return available && hasReference && matched;
        }
    }

    public Map<Long, SellerMeta> batchGetSellerMetas(Set<Long> storeIds) {
        if (storeIds == null || storeIds.isEmpty()) {
            return Map.of();
        }
        try {
            var stub = grpcStubFactory.blocking(SELLER_TARGET, SellerServiceGrpc::newBlockingStub);
            var request = BatchGetSellerMetaRequest.newBuilder()
                    .addAllStoreIds(storeIds)
                    .build();

            BatchGetSellerMetaResponse response = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .batchGetSellerMeta(request);
            return response.getSellersMap();
        } catch (Exception e) {
            log.error("SellerGrpcClient.batchGetSellerMetas.fail",
                    "Seller Service 批次呼叫失敗: " + e.getClass().getName() + ": " + e.getMessage(),
                    e);
            return Map.of();
        }
    }

    public SellerMeta getSellerMetaOrThrow(long storeId) {
        var stub = grpcStubFactory.blocking(SELLER_TARGET, SellerServiceGrpc::newBlockingStub);
        var request = BatchGetSellerMetaRequest.newBuilder()
                .addAllStoreIds(List.of(storeId))
                .build();
        BatchGetSellerMetaResponse response = stub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .batchGetSellerMeta(request);
        SellerMeta meta = response.getSellersMap().get(storeId);
        if (meta == null) {
            throw new IllegalStateException("查無賣家元資料，storeId=" + storeId);
        }
        return meta;
    }

    public SellerMeta getSellerMeta(long storeId) {
        try {
            var stub = grpcStubFactory.blocking(SELLER_TARGET, SellerServiceGrpc::newBlockingStub);
            var request = BatchGetSellerMetaRequest.newBuilder()
                    .addAllStoreIds(List.of(storeId))
                    .build();

            BatchGetSellerMetaResponse response = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .batchGetSellerMeta(request);
            return response.getSellersMap().get(storeId);
        } catch (Exception e) {
            log.error("SellerGrpcClient.getSellerMeta.fail",
                    "Seller Service 呼叫失敗: " + e.getClass().getName() + ": " + e.getMessage(),
                    e);
            return null;
        }
    }

    public List<Long> listPublicStoreIdsByCityCode(String cityCode) {
        var stub = grpcStubFactory.blocking(SELLER_TARGET, SellerServiceGrpc::newBlockingStub);
        var response = stub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .listPublicStoreIDsByCity(ListPublicStoreIDsByCityRequest.newBuilder()
                .setCity(cityCode)
                .build());
        if (response.getCode() != 0) {
            throw new IllegalArgumentException(response.getMessage());
        }
        List<Long> result = new ArrayList<>(response.getStoreIdsCount());
        for (String raw : response.getStoreIdsList()) {
            result.add(Long.parseLong(raw));
        }
        return result;
    }

    public List<PublicCityStores> listPublicStoresByCity() {
        var stub = grpcStubFactory.blocking(SELLER_TARGET, SellerServiceGrpc::newBlockingStub);
        var response = stub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .listPublicStoresByCity(ListPublicStoresByCityRequest.getDefaultInstance());
        if (response.getCode() != 0) {
            throw new IllegalStateException(response.getMessage());
        }
        return response.getCitiesList();
    }
}
