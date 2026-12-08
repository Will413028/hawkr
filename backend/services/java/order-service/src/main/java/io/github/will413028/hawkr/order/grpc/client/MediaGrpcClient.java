package io.github.will413028.hawkr.order.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.media.grpc.*;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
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

    public List<FinalizedAsset> finalizeImages(List<String> stagedTokens, String refType) {
        if (stagedTokens == null || stagedTokens.isEmpty()) {
            return new ArrayList<>();
        }
        FinalizeImagesRequest request = FinalizeImagesRequest.newBuilder()
                .addAllStagedTokens(stagedTokens)
                .setRefType(refType)
                .build();
        FinalizeImagesResponse response = getStub()
                .withDeadlineAfter(MEDIA_DEADLINE_SEC, TimeUnit.SECONDS)
                .finalizeImages(request);
        log.info("MediaGrpcClient.finalizeImages.success",
                "圖片轉正成功", "count", String.valueOf(response.getAssetsCount()));
        return response.getAssetsList();
    }

    public void linkImages(String refType, String refId, List<String> assetIds) {
        if (assetIds == null || assetIds.isEmpty()) {
            return;
        }
        LinkImagesRequest request = LinkImagesRequest.newBuilder()
                .setRefType(refType)
                .setRefId(refId)
                .addAllAssetIds(assetIds)
                .build();
        LinkImagesResponse response = getStub()
                .withDeadlineAfter(MEDIA_DEADLINE_SEC, TimeUnit.SECONDS)
                .linkImages(request);
        log.info("MediaGrpcClient.linkImages.success",
                "資產引用建立成功，linkedCount=" + response.getLinkedCount(), "refId", refId);
    }

    private MediaServiceGrpc.MediaServiceBlockingStub getStub() {
        return grpcStubFactory.blocking("media", MediaServiceGrpc::newBlockingStub);
    }
}
