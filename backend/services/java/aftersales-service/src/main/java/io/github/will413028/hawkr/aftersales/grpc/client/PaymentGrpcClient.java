package io.github.will413028.hawkr.aftersales.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.payment.grpc.*;
import org.springframework.stereotype.Component;

import java.util.concurrent.TimeUnit;

@Component
public class PaymentGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(PaymentGrpcClient.class);

    public static final long CREATE_REFUND_DEADLINE_SEC = 100L;

    public static final long INTERNAL_DEADLINE_SEC = 10L;

    private final GrpcStubFactory grpcStubFactory;

    public PaymentGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.grpcStubFactory = grpcStubFactory;
    }

    public CreateRefundResponse createRefund(String tradeNo, String amount, String reason, String refundNo) {
        log.info("PaymentGrpcClient.createRefund.start", "執行退款", "tradeNo", tradeNo);
        var stub = grpcStubFactory.blocking("payment", PaymentServiceGrpc::newBlockingStub)
                .withDeadlineAfter(CREATE_REFUND_DEADLINE_SEC, TimeUnit.SECONDS);
        var resp = stub.createRefund(
            CreateRefundRequest.newBuilder()
                .setTradeNo(tradeNo)
                .setAmount(amount)
                .setReason(reason)
                .setRefundNo(refundNo)
                .build()
        );
        log.info("PaymentGrpcClient.createRefund.done", "退款完成, code=" + resp.getCode(), "tradeNo", tradeNo);
        return resp;
    }

    public GetRefundResponse getRefund(String refundNo) {
        var stub = grpcStubFactory.blocking("payment", PaymentServiceGrpc::newBlockingStub)
                .withDeadlineAfter(INTERNAL_DEADLINE_SEC, TimeUnit.SECONDS);
        return stub.getRefund(GetRefundRequest.newBuilder().setRefundNo(refundNo).build());
    }

    public BatchGetRefundProviderStatusResponse batchGetRefundProviderStatusByCaseIds(java.util.List<String> caseIds) {
        var stub = grpcStubFactory.blocking("payment", PaymentServiceGrpc::newBlockingStub)
                .withDeadlineAfter(INTERNAL_DEADLINE_SEC, TimeUnit.SECONDS);
        return stub.batchGetRefundProviderStatusByCaseIds(
                BatchGetRefundProviderStatusByCaseIdsRequest.newBuilder()
                        .addAllCaseIds(caseIds)
                        .build());
    }

}
