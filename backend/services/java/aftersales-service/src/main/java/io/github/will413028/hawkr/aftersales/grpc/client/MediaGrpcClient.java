package io.github.will413028.hawkr.aftersales.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AssetReferenceType;
import io.github.will413028.hawkr.media.grpc.*;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.concurrent.TimeUnit;

@Component
public class MediaGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(MediaGrpcClient.class);

    public static final long MEDIA_DEADLINE_SEC = 20L;

    private final GrpcStubFactory grpcStubFactory;

    public MediaGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    private MediaServiceGrpc.MediaServiceBlockingStub stub() {
        return grpcStubFactory.blocking("media", MediaServiceGrpc::newBlockingStub)
                .withDeadlineAfter(MEDIA_DEADLINE_SEC, TimeUnit.SECONDS);
    }

    public FinalizeImagesResponse finalizeImages(List<String> stagedTokens) {
        return finalizeImages(stagedTokens, AssetReferenceType.AFTERSALE.value());
    }

    public FinalizeImagesResponse finalizeImages(List<String> stagedTokens, String refType) {
        log.info("MediaGrpcClient.finalizeImages.start", "圖片轉正, count=" + stagedTokens.size() + ", refType=" + refType);
        var resp = stub().finalizeImages(
                FinalizeImagesRequest.newBuilder()
                        .addAllStagedTokens(stagedTokens)
                        .setRefType(refType)
                        .build()
        );
        log.info("MediaGrpcClient.finalizeImages.done", "圖片轉正完成, code=" + resp.getCode());
        return resp;
    }

    public LinkImagesResponse linkImages(String refType, String refId, List<Long> assetIds) {
        log.info("MediaGrpcClient.linkImages.start", "連結圖片, refType=" + refType, "refId", refId);
        List<String> assetIdStrings = assetIds.stream()
                .map(String::valueOf)
                .toList();
        var resp = stub().linkImages(
                LinkImagesRequest.newBuilder()
                        .setRefType(refType)
                        .setRefId(refId)
                        .addAllAssetIds(assetIdStrings)
                        .build()
        );
        log.info("MediaGrpcClient.linkImages.done", "連結圖片完成, code=" + resp.getCode(), "refId", refId);
        return resp;
    }
}
