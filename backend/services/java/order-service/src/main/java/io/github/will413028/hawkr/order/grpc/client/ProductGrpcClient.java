package io.github.will413028.hawkr.order.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.grpc.BatchGetProductForCheckoutRequest;
import io.github.will413028.hawkr.product.grpc.BatchGetProductForCheckoutResponse;
import io.github.will413028.hawkr.product.grpc.DeductStockRequest;
import io.github.will413028.hawkr.product.grpc.GetProductResponse;
import io.github.will413028.hawkr.product.grpc.GetPublicProductRequest;
import io.github.will413028.hawkr.product.grpc.GetStockRequest;
import io.github.will413028.hawkr.product.grpc.GetStockResponse;
import io.github.will413028.hawkr.product.grpc.ProductServiceGrpc;
import io.github.will413028.hawkr.product.grpc.RestoreStockRequest;
import io.github.will413028.hawkr.product.grpc.StockItem;
import io.github.will413028.hawkr.product.grpc.StockOperationResponse;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.concurrent.TimeUnit;

@Component
public class ProductGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(ProductGrpcClient.class);

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final ProductServiceGrpc.ProductServiceBlockingStub productStub;

    public ProductGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.productStub = grpcStubFactory.blocking("product", ProductServiceGrpc::newBlockingStub);
    }

    public StockOperationResponse deductStock(String stockTxId, List<StockItem> items) {
        log.info("ProductGrpcClient.deductStock.start", "扣減庫存", "stockTxId", stockTxId);
        DeductStockRequest request = DeductStockRequest.newBuilder()
                .setStockTxId(stockTxId)
                .addAllItems(items)
                .build();
        StockOperationResponse response = productStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .deductStock(request);
        log.info("ProductGrpcClient.deductStock.done", "扣減庫存完成", "status", response.getStatus());
        return response;
    }

    public StockOperationResponse restoreStock(String stockTxId, List<StockItem> items) {
        log.info("ProductGrpcClient.restoreStock.start", "歸還庫存", "stockTxId", stockTxId);
        RestoreStockRequest request = RestoreStockRequest.newBuilder()
                .setStockTxId(stockTxId)
                .addAllItems(items)
                .build();
        StockOperationResponse response = productStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .restoreStock(request);
        log.info("ProductGrpcClient.restoreStock.done", "歸還庫存完成", "status", response.getStatus());
        return response;
    }

    public GetStockResponse getStock(List<String> skuIds) {
        GetStockRequest request = GetStockRequest.newBuilder()
                .addAllSkuIds(skuIds)
                .build();
        return productStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .getStock(request);
    }

    public GetProductResponse getPublicProduct(String productId) {
        log.info("ProductGrpcClient.getPublicProduct.start", "取得商品資訊",
                "productId", productId);
        GetPublicProductRequest request = GetPublicProductRequest.newBuilder()
                .setProductId(productId)
                .build();
        GetProductResponse response = productStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .getPublicProduct(request);
        log.info("ProductGrpcClient.getPublicProduct.done", "取得商品資訊完成",
                "productId", productId);
        return response;
    }

    public BatchGetProductForCheckoutResponse batchGetProductForCheckout(java.util.List<String> skuIds) {
        log.info("ProductGrpcClient.batchGetProductForCheckout.start",
                "結帳鏈路批次商品查詢", "skuIdsCount", String.valueOf(skuIds.size()));
        BatchGetProductForCheckoutRequest request = BatchGetProductForCheckoutRequest.newBuilder()
                .addAllSkuIds(skuIds)
                .build();
        BatchGetProductForCheckoutResponse response = productStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .batchGetProductForCheckout(request);
        log.info("ProductGrpcClient.batchGetProductForCheckout.done",
                "結帳鏈路批次商品查詢完成", "returnedCount", String.valueOf(response.getDataCount()));
        return response;
    }
}
