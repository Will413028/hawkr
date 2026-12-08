package io.github.will413028.hawkr.aftersales.grpc.client;

import io.github.will413028.hawkr.aftersales.exception.AfterSalesBusinessException;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.order.grpc.*;
import org.springframework.stereotype.Component;

import java.util.concurrent.TimeUnit;

@Component
public class OrderGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(OrderGrpcClient.class);

    public static final long INTERNAL_DEADLINE_SEC = 10L;

    private final GrpcStubFactory grpcStubFactory;

    public OrderGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    public GetOrderForAfterSalesResponse getOrderForAfterSales(String orderNo) {
        log.info("OrderGrpcClient.getOrderForAfterSales.start", "查詢售後訂單資訊", "orderNo", orderNo);
        var stub = grpcStubFactory.blocking("order", OrderServiceGrpc::newBlockingStub)
                .withDeadlineAfter(INTERNAL_DEADLINE_SEC, TimeUnit.SECONDS);
        var resp = stub.getOrderForAfterSales(
            GetOrderForAfterSalesRequest.newBuilder().setOrderNo(orderNo).build()
        );
        log.info("OrderGrpcClient.getOrderForAfterSales.done", "查詢售後訂單資訊完成, code=" + resp.getCode(), "orderNo", orderNo);
        if (resp.getCode() != GrpcResponseCode.SUCCESS.code()) {
            throw new AfterSalesBusinessException(GrpcResponseCode.ORDER_QUERY_FAILED, resp.getMessage());
        }
        return resp;
    }

    public CancelOrderInternalResponse cancelOrderInternal(String orderNo, String reason, String remark, String cancelByRole) {
        log.info("OrderGrpcClient.cancelOrderInternal.start", "售後內部取消訂單", "orderNo", orderNo);
        var stub = grpcStubFactory.blocking("order", OrderServiceGrpc::newBlockingStub)
                .withDeadlineAfter(INTERNAL_DEADLINE_SEC, TimeUnit.SECONDS);
        var resp = stub.cancelOrderInternal(
            CancelOrderInternalRequest.newBuilder()
                .setOrderNo(orderNo)
                .setCancelReason(reason)
                .setCancelRemark(remark)
                .setCancelByRole(cancelByRole)
                .build()
        );
        log.info("OrderGrpcClient.cancelOrderInternal.done", "售後內部取消訂單完成, code=" + resp.getCode(), "orderNo", orderNo);
        if (resp.getCode() != GrpcResponseCode.SUCCESS.code()) {
            throw new AfterSalesBusinessException(GrpcResponseCode.ORDER_QUERY_FAILED, resp.getMessage());
        }
        return resp;
    }
}
