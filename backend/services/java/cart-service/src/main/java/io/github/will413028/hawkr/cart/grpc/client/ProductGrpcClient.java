package io.github.will413028.hawkr.cart.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.grpc.GetProductSimpleRequest;
import io.github.will413028.hawkr.product.grpc.GetProductSimpleResponse;
import io.github.will413028.hawkr.product.grpc.BatchGetSkuCartInfoRequest;
import io.github.will413028.hawkr.product.grpc.BatchGetSkuCartInfoResponse;
import io.github.will413028.hawkr.product.grpc.SkuCartInfo;
import io.github.will413028.hawkr.product.grpc.ProductServiceGrpc;
import org.springframework.stereotype.Component;

import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;

@Component
public class ProductGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(ProductGrpcClient.class);
    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final GrpcStubFactory grpcStubFactory;

    public ProductGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    public GetProductSimpleResponse getProductSimple(String skuId) {
        var stub = grpcStubFactory.blocking("product", ProductServiceGrpc::newBlockingStub);
        var request = GetProductSimpleRequest.newBuilder()
                .setSkuId(skuId)
                .build();

        log.info("ProductGrpcClient.getProductSimple.call", "呼叫 Product Service", "skuId", skuId);
        return stub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .getProductSimple(request);
    }

    public Map<String, SkuCartInfo> batchGetSkuCartInfo(List<String> skuIds) {
        if (skuIds == null || skuIds.isEmpty()) {
            return Collections.emptyMap();
        }

        try {
            var stub = grpcStubFactory.blocking("product", ProductServiceGrpc::newBlockingStub);
            var request = BatchGetSkuCartInfoRequest.newBuilder()
                    .addAllSkuIds(skuIds)
                    .build();

            log.info("ProductGrpcClient.batchGetSkuCartInfo.call",
                    "批次查詢 SKU 購物車資訊，數量=" + skuIds.size());

            BatchGetSkuCartInfoResponse response = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .batchGetSkuCartInfo(request);
            return response.getSkusMap();
        } catch (Exception e) {
            log.error("ProductGrpcClient.batchGetSkuCartInfo.fail",
                    "Product Service 批次查詢失敗，降級為空", e);
            return Collections.emptyMap();
        }
    }
}
