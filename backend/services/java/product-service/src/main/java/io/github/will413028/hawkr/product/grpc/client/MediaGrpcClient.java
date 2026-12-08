package io.github.will413028.hawkr.product.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.grpc.GrpcClientErrorTranslator;
import io.github.will413028.hawkr.media.grpc.*;
import io.github.will413028.hawkr.product.exception.ProductBusinessException;
import io.grpc.StatusRuntimeException;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.TimeUnit;
import java.util.stream.Collectors;

@Component
public class MediaGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(MediaGrpcClient.class);

    private static final int MAX_RETRIES = 3;
    private static final long RETRY_DELAY_MS = 500;
    private static final String MEDIA_TARGET = "media";

    public static final long MEDIA_DEADLINE_SEC = 20L;

    private final GrpcStubFactory grpcStubFactory;

    public MediaGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    public List<FinalizedImage> finalizeImages(List<String> stagedTokens, String refType) {
        if (stagedTokens == null || stagedTokens.isEmpty()) {
            return new ArrayList<>();
        }

        FinalizeImagesRequest request = FinalizeImagesRequest.newBuilder()
                .addAllStagedTokens(stagedTokens)
                .setRefType(refType)
                .build();

        FinalizeImagesResponse response = executeWithRetry(
                "FinalizeImages",
                () -> getStub()
                        .withDeadlineAfter(MEDIA_DEADLINE_SEC, TimeUnit.SECONDS)
                        .finalizeImages(request)
        );

        if (response.getCode() != GrpcResponseCode.SUCCESS.code()) {
            throw new ProductBusinessException(finalizeFailureCode(response.getCode()), response.getMessage());
        }
        if (response.getAssetsCount() != stagedTokens.size()) {
            throw new ProductBusinessException(GrpcResponseCode.INTERNAL_ERROR,
                    "圖片轉正結果與請求不符，requested=" + stagedTokens.size()
                            + "，finalized=" + response.getAssetsCount());
        }

        List<FinalizedImage> results = response.getAssetsList().stream()
                .map(asset -> new FinalizedImage(
                        asset.getStagedToken(),
                        asset.getAssetId(),
                        asset.getObjectKey()
                ))
                .collect(Collectors.toList());

        log.info("success", "圖片轉正成功，count=" + results.size());

        return results;
    }

    public void linkImages(List<String> assetIds, String refType, String refId) {
        if (assetIds == null || assetIds.isEmpty()) {
            return;
        }

        LinkImagesRequest request = LinkImagesRequest.newBuilder()
                .setRefType(refType)
                .setRefId(refId)
                .addAllAssetIds(assetIds)
                .build();

        LinkImagesResponse response = executeWithRetry(
                "LinkImages",
                () -> getStub()
                        .withDeadlineAfter(MEDIA_DEADLINE_SEC, TimeUnit.SECONDS)
                        .linkImages(request)
        );

        log.info("success", "資產引用建立成功，linked_count=" + response.getLinkedCount() + "，ref_type=" + refType, "ref_id", refId);
    }

    public void unlinkImages(List<String> assetIds, String refType, String refId) {
        if (assetIds == null || assetIds.isEmpty()) {
            return;
        }

        UnlinkImagesRequest request = UnlinkImagesRequest.newBuilder()
                .setRefType(refType)
                .setRefId(refId)
                .addAllAssetIds(assetIds)
                .build();

        UnlinkImagesResponse response = executeWithRetry(
                "UnlinkImages",
                () -> getStub()
                        .withDeadlineAfter(MEDIA_DEADLINE_SEC, TimeUnit.SECONDS)
                        .unlinkImages(request)
        );

        log.info("success", "資產引用解除成功，unlinked_count=" + response.getUnlinkedCount() + "，ref_type=" + refType, "ref_id", refId);
    }

    public void releaseReferences(String refType, List<String> refIds) {
        if (refIds == null || refIds.isEmpty()) {
            return;
        }

        ReleaseReferencesRequest request = ReleaseReferencesRequest.newBuilder()
                .setRefType(refType)
                .addAllRefIds(refIds)
                .build();

        ReleaseReferencesResponse response = executeWithRetry(
                "ReleaseReferences",
                () -> getStub()
                        .withDeadlineAfter(MEDIA_DEADLINE_SEC, TimeUnit.SECONDS)
                        .releaseReferences(request)
        );

        log.info("success", "資產引用釋放成功，released_count=" + response.getReleasedCount() + "，ref_type=" + refType);
    }

    private MediaServiceGrpc.MediaServiceBlockingStub getStub() {
        return grpcStubFactory.blocking(MEDIA_TARGET, MediaServiceGrpc::newBlockingStub);
    }

    private <T> T executeWithRetry(String operation, GrpcCall<T> call) {
        int attempt = 0;
        StatusRuntimeException lastException = null;

        while (attempt < MAX_RETRIES) {
            attempt++;
            try {
                return call.execute();
            } catch (StatusRuntimeException e) {
                lastException = e;
                log.warn("retry", "gRPC 呼叫失敗，準備重試 attempt=" + attempt + "/" + MAX_RETRIES + "，" + e.getMessage(), "operation", operation);

                if (attempt < MAX_RETRIES) {
                    try {
                        Thread.sleep(RETRY_DELAY_MS);
                    } catch (InterruptedException ie) {
                        Thread.currentThread().interrupt();
                        throw new ProductBusinessException(GrpcResponseCode.INTERNAL_ERROR,
                                operation + " 重試被中斷");
                    }
                }
            }
        }

        log.error("exhausted", "重試次數已用盡，operation=" + operation + "，max_retries=" + MAX_RETRIES);

        throw GrpcClientErrorTranslator.translate(lastException, ProductBusinessException::new);
    }

    private GrpcResponseCode finalizeFailureCode(int mediaCode) {
        try {
            return GrpcResponseCode.fromCode(mediaCode);
        } catch (IllegalArgumentException e) {
            return GrpcResponseCode.INTERNAL_ERROR;
        }
    }

    private String generateIdempotencyKey(String operation, String refType, String refId) {
        return String.format("%s:%s:%s:%d", operation, refType, refId, System.currentTimeMillis());
    }

    @FunctionalInterface
    private interface GrpcCall<T> {
        T execute();
    }

    public static class FinalizedImage {
        private final String stagedToken;
        private final String assetId;
        private final String objectKey;

        public FinalizedImage(String stagedToken, String assetId, String objectKey) {
            this.stagedToken = stagedToken;
            this.assetId = assetId;
            this.objectKey = objectKey;
        }

        public String getStagedToken() {
            return stagedToken;
        }

        public String getAssetId() {
            return assetId;
        }

        public String getObjectKey() {
            return objectKey;
        }
    }
}
