package io.github.will413028.hawkr.aftersales.grpc.client;

import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.seller.grpc.GetSellerBatchRequest;
import io.github.will413028.hawkr.seller.grpc.ResolvePrincipalsRequest;
import io.github.will413028.hawkr.seller.grpc.ResolvePrincipalsResponse;
import io.github.will413028.hawkr.seller.grpc.SellerBatchResponse;
import io.github.will413028.hawkr.seller.grpc.SellerInfo;
import io.github.will413028.hawkr.seller.grpc.SellerServiceGrpc;
import org.springframework.stereotype.Component;

import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;

@Component
public class SellerGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(SellerGrpcClient.class);

    public static final long PRINCIPAL_RESOLVE_DEADLINE_SEC = 5L;

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final SellerServiceGrpc.SellerServiceBlockingStub sellerStub;

    public SellerGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.sellerStub = grpcStubFactory.blocking("seller", SellerServiceGrpc::newBlockingStub);
    }

    public Map<Long, SellerInfo> getSellerProfiles(List<Long> storeIds) {
        if (storeIds == null || storeIds.isEmpty()) {
            return Collections.emptyMap();
        }
        try {
            GetSellerBatchRequest request = GetSellerBatchRequest.newBuilder()
                    .addAllStoreIds(storeIds)
                    .build();
            SellerBatchResponse response = sellerStub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .getSellerBatch(request);
            Map<Long, SellerInfo> result = new HashMap<>();
            for (SellerInfo info : response.getDataList()) {
                result.put(Long.parseLong(info.getStoreId()), info);
            }
            return result;
        } catch (Exception e) {
            log.warn("SellerGrpcClient.getSellerProfiles.error",
                    "賣家資訊查詢失敗，降級回空 map: " + e.getMessage(),
                    "count", String.valueOf(storeIds.size()));
            return Collections.emptyMap();
        }
    }

    public Long resolveAccountIdForStore(Long storeId) {
        if (storeId == null) {
            return null;
        }
        try {
            ResolvePrincipalsRequest request = ResolvePrincipalsRequest.newBuilder()
                    .addAllIds(List.of(storeId))
                    .build();
            ResolvePrincipalsResponse response = sellerStub
                    .withDeadlineAfter(PRINCIPAL_RESOLVE_DEADLINE_SEC, TimeUnit.SECONDS)
                    .resolvePrincipals(request);
            if (response.getCode() != 0) {
                throw new IllegalStateException("ResolvePrincipals code=" + response.getCode());
            }
            PrincipalResolution resolution =
                    PrincipalResolution.of(response.getPrincipalsMap(), response.getUnresolvedIdsList());
            if (resolution.isUnresolved(storeId)) {
                log.warn("SellerGrpcClient.resolveAccountIdForStore.unresolved",
                        "store_id 查無存活店家（已關閉或不存在），該筆通知的 seller_account_id 帶 0",
                        "storeId", String.valueOf(storeId));
                return 0L;
            }
            return resolution.principals().get(storeId);
        } catch (Exception e) {
            log.warn("SellerGrpcClient.resolveAccountIdForStore.error",
                    "store_id 反解 account_id 失敗，該筆通知的 seller_account_id 將降級: " + e.getMessage(),
                    "storeId", String.valueOf(storeId));
            return null;
        }
    }
}
