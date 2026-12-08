package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.PaymentTransactionStatus;
import io.github.will413028.hawkr.order.grpc.client.PaymentGrpcClient;
import io.github.will413028.hawkr.order.mq.PaymentEventHandler;
import io.github.will413028.hawkr.order.util.HashUtil;
import io.github.will413028.hawkr.payment.grpc.GetActivePaymentStatusByOrderNoResponse;
import io.github.will413028.hawkr.payment.grpc.PaymentDetail;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;
import org.springframework.stereotype.Service;

@Service
public class OrderExpiryCancellationService {
    private static final ObsLogger log = ObsLogger.forClass(OrderExpiryCancellationService.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final PaymentGrpcClient paymentGrpcClient;
    private final PaymentEventHandler paymentEventHandler;
    private final CouponReleaseService couponReleaseService;

    public OrderExpiryCancellationService(
            PaymentGrpcClient paymentGrpcClient,
            PaymentEventHandler paymentEventHandler,
            CouponReleaseService couponReleaseService
    ) {
        this.paymentGrpcClient = paymentGrpcClient;
        this.paymentEventHandler = paymentEventHandler;
        this.couponReleaseService = couponReleaseService;
    }

    public boolean cancelPendingOrder(String orderNo, String cancelReason) {
        if (convergeIfAlreadyPaid(orderNo)) {
            return false;
        }

        PaymentEventHandler.CancelInfo info = paymentEventHandler.cancelExpiredOrderInTx(orderNo, cancelReason);
        if (info == null) {
            return false;
        }

        compensateAfterCancel(info);
        return true;
    }

    private boolean convergeIfAlreadyPaid(String orderNo) {
        GetActivePaymentStatusByOrderNoResponse response;
        try {
            response = paymentGrpcClient.getActivePaymentStatusByOrderNo(orderNo);
        } catch (Exception e) {
            log.warn("OrderExpiryCancellationService.gate.rpcFailed",
                    "取消前反查付款狀態失敗，保守跳過取消待下輪重試: orderNo=" + orderNo + ", err=" + e.getMessage());
            return true;
        }

        if (response.getCode() != GrpcResponseCode.SUCCESS.code()) {
            log.warn("OrderExpiryCancellationService.gate.nonSuccess",
                    "取消前反查回非成功碼，保守跳過取消待下輪重試: orderNo=" + orderNo + ", code=" + response.getCode());
            return true;
        }

        PaymentDetail detail = response.getData();
        if (!PaymentTransactionStatus.PAID.value().equals(detail.getStatus())) {
            return false;
        }

        JsonNode payload = buildPaymentSuccessPayload(orderNo, detail);
        String body = payload.toString();
        paymentEventHandler.handlePaymentSuccess(payload, body, HashUtil.sha256Hex(body));
        log.info("OrderExpiryCancellationService.gate.converged",
                "訂單付款已成功，跳過取消並收斂為 PAID: tradeNo=" + detail.getTradeNo(),
                "orderNo", orderNo);
        return true;
    }

    private JsonNode buildPaymentSuccessPayload(String orderNo, PaymentDetail detail) {
        ObjectNode payload = MAPPER.createObjectNode();
        payload.put("trade_no", detail.getTradeNo());
        payload.put("order_id", detail.getOrderId().isEmpty() ? orderNo : detail.getOrderId());
        payload.put("amount", parseAmount(detail.getAmount()));
        payload.put("pay_time", toIsoPayTime(detail.getPayTime()));
        payload.put("payment_type", detail.getPaymentType());
        return payload;
    }

    private static long parseAmount(String amountStr) {
        try {
            return (amountStr == null || amountStr.isEmpty()) ? 0L : Long.parseLong(amountStr.trim());
        } catch (NumberFormatException e) {
            return 0L;
        }
    }

    private static String toIsoPayTime(String epochMillisStr) {
        try {
            if (epochMillisStr == null || epochMillisStr.isEmpty()) {
                return "";
            }
            return DateTimeUtils.fromEpochMillis(Long.parseLong(epochMillisStr.trim())).toString();
        } catch (NumberFormatException e) {
            return "";
        }
    }

    private void compensateAfterCancel(PaymentEventHandler.CancelInfo info) {
        String couponInstanceId = info.couponInstanceId();
        if (couponInstanceId != null && !couponInstanceId.isEmpty()) {
            couponReleaseService.release(info.orderNo(), couponInstanceId);
        }
    }
}
