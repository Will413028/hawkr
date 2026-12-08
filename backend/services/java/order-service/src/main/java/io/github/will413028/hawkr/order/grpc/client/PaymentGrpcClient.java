package io.github.will413028.hawkr.order.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.payment.grpc.*;
import org.springframework.stereotype.Component;
import java.util.concurrent.TimeUnit;

@Component
public class PaymentGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(PaymentGrpcClient.class);

    public static final long MONEY_MOVEMENT_DEADLINE_SEC = 100L;

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final PaymentServiceGrpc.PaymentServiceBlockingStub paymentStub;

    public PaymentGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.paymentStub = grpcStubFactory.blocking("payment", PaymentServiceGrpc::newBlockingStub);
    }

    public GetActivePaymentStatusByOrderNoResponse getActivePaymentStatusByOrderNo(String orderNo) {
        log.info("PaymentGrpcClient.getActivePaymentStatusByOrderNo.start", "反查訂單付款狀態", "orderNo", orderNo);
        GetActivePaymentStatusByOrderNoRequest request = GetActivePaymentStatusByOrderNoRequest.newBuilder()
                .setOrderNo(orderNo)
                .build();
        GetActivePaymentStatusByOrderNoResponse response = paymentStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .getActivePaymentStatusByOrderNo(request);
        log.info("PaymentGrpcClient.getActivePaymentStatusByOrderNo.done",
                "反查付款狀態回應 code=" + response.getCode(), "orderNo", orderNo);
        return response;
    }

    public GrantPaymentResponse grantPayment(String orderNo) {
        log.info("PaymentGrpcClient.grantPayment.start", "發起撥款指示", "orderNo", orderNo);
        GrantPaymentRequest request = GrantPaymentRequest.newBuilder()
                .setOrderNo(orderNo)
                .build();
        GrantPaymentResponse response = paymentStub
                .withDeadlineAfter(MONEY_MOVEMENT_DEADLINE_SEC, TimeUnit.SECONDS)
                .grantPayment(request);
        log.info("PaymentGrpcClient.grantPayment.done", "撥款指示回應 code=" + response.getCode(), "orderNo", orderNo);
        return response;
    }

    public String createRefund(String tradeNo, long amount, String reason) {
        return createRefund(tradeNo, amount, reason, null);
    }

    public String createRefund(String tradeNo, long amount, String reason, String idempotencyKey) {
        log.info("PaymentGrpcClient.createRefund.start",
                "建立退款 tradeNo=" + tradeNo + " amount=" + amount + " idempotencyKey=" + idempotencyKey);
        CreateRefundRequest.Builder builder = CreateRefundRequest.newBuilder()
                .setTradeNo(tradeNo)
                .setAmount(String.valueOf(amount))
                .setReason(reason);
        if (idempotencyKey != null && !idempotencyKey.isBlank()) {
            builder.setRefundNo(idempotencyKey);
        }
        CreateRefundResponse response = paymentStub
                .withDeadlineAfter(MONEY_MOVEMENT_DEADLINE_SEC, TimeUnit.SECONDS)
                .createRefund(builder.build());
        if (response.getCode() != GrpcResponseCode.SUCCESS.code()) {
            throw new IllegalStateException("createRefund 失敗: code=" + response.getCode()
                    + ", message=" + response.getMessage() + ", tradeNo=" + tradeNo);
        }
        log.info("PaymentGrpcClient.createRefund.done", "退款回應 ok",
                "tradeNo", tradeNo);
        return response.getData().getRefundNo();
    }

    public void closePaymentByOrderNo(String orderNo) {
        log.info("PaymentGrpcClient.closePaymentByOrderNo.start", "關閉付款交易", "orderNo", orderNo);
        ClosePaymentByOrderNoRequest request = ClosePaymentByOrderNoRequest.newBuilder()
                .setOrderNo(orderNo)
                .build();
        ClosePaymentByOrderNoResponse response = paymentStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .closePaymentByOrderNo(request);
        log.info("PaymentGrpcClient.closePaymentByOrderNo.done", "關閉付款交易回應 code=" + response.getCode(), "orderNo", orderNo);
    }

    public BatchGetProviderStatusByOrderIdsResponse batchGetProviderStatusByOrderIds(java.util.List<String> orderIds) {
        return paymentStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .batchGetProviderStatusByOrderIds(
                BatchGetProviderStatusByOrderIdsRequest.newBuilder()
                        .addAllOrderIds(orderIds)
                        .build());
    }

    public BatchGetRefundProviderStatusResponse batchGetRefundProviderStatusByOrderIds(java.util.List<String> orderIds) {
        return paymentStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .batchGetRefundProviderStatusByOrderIds(
                BatchGetRefundProviderStatusByOrderIdsRequest.newBuilder()
                        .addAllOrderIds(orderIds)
                        .build());
    }
}
