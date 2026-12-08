package io.github.will413028.hawkr.order.grpc.client;

import io.github.will413028.hawkr.aftersales.grpc.AfterSalesServiceGrpc;
import io.github.will413028.hawkr.aftersales.grpc.CancelActiveCaseOnConfirmReceiptRequest;
import io.github.will413028.hawkr.aftersales.grpc.CancelActiveCaseOnConfirmReceiptResponse;
import io.github.will413028.hawkr.aftersales.grpc.GetOrderPayoutHoldRequest;
import io.github.will413028.hawkr.aftersales.grpc.GetOrderPayoutHoldResponse;
import io.github.will413028.hawkr.aftersales.grpc.GetSellerCaseClassificationRequest;
import io.github.will413028.hawkr.aftersales.grpc.GetSellerCaseClassificationResponse;
import io.github.will413028.hawkr.aftersales.grpc.HasActiveCaseRequest;
import io.github.will413028.hawkr.aftersales.grpc.HasActiveCaseResponse;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.proto.ProtoConversionUtils;
import org.springframework.stereotype.Component;

@Component
public class AfterSalesGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(AfterSalesGrpcClient.class);

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final AfterSalesServiceGrpc.AfterSalesServiceBlockingStub stub;

    public AfterSalesGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.stub = grpcStubFactory.blocking("aftersales", AfterSalesServiceGrpc::newBlockingStub);
    }

    public boolean hasActiveCase(String orderNo) {
        try {
            HasActiveCaseResponse resp = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, java.util.concurrent.TimeUnit.SECONDS)
                    .hasActiveCase(
                    HasActiveCaseRequest.newBuilder().setOrderNo(orderNo).build());
            return resp.getHasActive();
        } catch (Exception e) {
            log.warn("AfterSalesGrpcClient.hasActiveCase.error",
                    "反查活躍 case 失敗，保守視為仍有活躍: " + e.getMessage(), "orderNo", orderNo);
            return true;
        }
    }

    public static final long PAYOUT_HOLD_DEADLINE_SEC = 5L;

    public enum PayoutHoldReason { NONE, ACTIVE_CASE, APPEAL_WINDOW_OPEN, APPEAL_IN_FLIGHT, LOOKUP_FAILED }

    public record PayoutHold(boolean hold, java.time.LocalDateTime holdUntil, PayoutHoldReason reason, String caseNo) {}

    public PayoutHold getPayoutHold(String orderNo) {
        try {
            GetOrderPayoutHoldResponse resp = stub
                    .withDeadlineAfter(PAYOUT_HOLD_DEADLINE_SEC, java.util.concurrent.TimeUnit.SECONDS)
                    .getOrderPayoutHold(
                            GetOrderPayoutHoldRequest.newBuilder().setOrderNo(orderNo).build());
            if (resp.getCode() != 0) {
                log.warn("AfterSalesGrpcClient.getPayoutHold.bizError",
                        "撥款資格反查回非 0（fail-closed 視為 hold）code=" + resp.getCode()
                                + ", message=" + resp.getMessage(), "orderNo", orderNo);
                return new PayoutHold(true, null, PayoutHoldReason.LOOKUP_FAILED, null);
            }
            if (!resp.getHold()) {
                return new PayoutHold(false, null, PayoutHoldReason.NONE, null);
            }
            java.time.LocalDateTime holdUntil = resp.getHoldUntil().isEmpty()
                    ? null
                    : ProtoConversionUtils.parseIso8601Required(resp.getHoldUntil(), "holdUntil");
            return new PayoutHold(true, holdUntil, toReason(resp.getReason()), resp.getCaseNo());
        } catch (Exception e) {
            log.warn("AfterSalesGrpcClient.getPayoutHold.error",
                    "撥款資格反查失敗（fail-closed 視為 hold）: " + e.getMessage(), "orderNo", orderNo);
            return new PayoutHold(true, null, PayoutHoldReason.LOOKUP_FAILED, null);
        }
    }

    private static PayoutHoldReason toReason(GetOrderPayoutHoldResponse.Reason reason) {
        return switch (reason) {
            case NONE -> PayoutHoldReason.NONE;
            case APPEAL_WINDOW_OPEN -> PayoutHoldReason.APPEAL_WINDOW_OPEN;
            case APPEAL_IN_FLIGHT -> PayoutHoldReason.APPEAL_IN_FLIGHT;
            default -> PayoutHoldReason.ACTIVE_CASE;
        };
    }

    public SellerCaseClassification getSellerCaseClassification(long storeId) {
        try {
            GetSellerCaseClassificationResponse resp = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, java.util.concurrent.TimeUnit.SECONDS)
                    .getSellerCaseClassification(
                    GetSellerCaseClassificationRequest.newBuilder().setStoreId(storeId).build());
            return new SellerCaseClassification(
                    ProtoConversionUtils.parseLongOrDefault(resp.getActiveCaseCount(), 0L),
                    resp.getActiveOrderNosList(),
                    resp.getCompletedOverrideOrderNosList());
        } catch (Exception e) {
            log.warn("AfterSalesGrpcClient.getSellerCaseClassification.error",
                    "賣家售後分類失敗: " + e.getMessage(), "storeId", String.valueOf(storeId));
            throw new RuntimeException("getSellerCaseClassification failed for seller " + storeId, e);
        }
    }

    public enum ConfirmReceiptOutcome { NO_ACTIVE_CASE, TERMINATED, BLOCKED }

    public record ConfirmReceiptCaseResult(ConfirmReceiptOutcome outcome, String caseNo, String blockingStatus) {}

    public ConfirmReceiptCaseResult cancelActiveCaseOnConfirmReceipt(String orderNo, long buyerId) {
        try {
            CancelActiveCaseOnConfirmReceiptResponse resp = stub
                    .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, java.util.concurrent.TimeUnit.SECONDS)
                    .cancelActiveCaseOnConfirmReceipt(
                    CancelActiveCaseOnConfirmReceiptRequest.newBuilder()
                            .setOrderNo(orderNo)
                            .setBuyerId(buyerId)
                            .build());
            ConfirmReceiptOutcome outcome = switch (resp.getResult()) {
                case NO_ACTIVE_CASE -> ConfirmReceiptOutcome.NO_ACTIVE_CASE;
                case TERMINATED -> ConfirmReceiptOutcome.TERMINATED;
                case BLOCKED -> ConfirmReceiptOutcome.BLOCKED;
                default -> throw new IllegalStateException("unexpected result: " + resp.getResult());
            };
            return new ConfirmReceiptCaseResult(outcome, resp.getCaseNo(), resp.getBlockingStatus());
        } catch (Exception e) {
            log.warn("AfterSalesGrpcClient.cancelActiveCaseOnConfirmReceipt.error",
                    "確認收貨同步處置售後失敗(fail-closed，擋住確認收貨): " + e.getMessage(), "orderNo", orderNo);
            throw new RuntimeException("cancelActiveCaseOnConfirmReceipt failed for order " + orderNo, e);
        }
    }
}
