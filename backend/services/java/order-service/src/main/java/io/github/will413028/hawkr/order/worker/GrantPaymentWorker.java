package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.GrantPaymentTaskEntity;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.grpc.client.AfterSalesGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.PaymentGrpcClient;
import io.github.will413028.hawkr.order.repository.GrantPaymentTaskRepository;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.order.mq.OrderEventPublisher;
import io.github.will413028.hawkr.order.mq.dto.PayoutCompletedPayload;
import io.github.will413028.hawkr.payment.grpc.GrantPaymentResponse;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.micrometer.core.instrument.Counter;
import io.micrometer.core.instrument.MeterRegistry;

import java.time.LocalDateTime;
import java.util.List;

@Component
public class GrantPaymentWorker {
    private static final ObsLogger log = ObsLogger.forClass(GrantPaymentWorker.class);

    private static final int BATCH_SIZE = 20;

    static final long CLAIM_LEASE_SEC = 120L;

    private final GrantPaymentTaskRepository grantPaymentTaskRepository;
    private final PaymentGrpcClient paymentGrpcClient;
    private final OrderRepository orderRepository;
    private final OrderEventPublisher orderEventPublisher;
    private final io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient sellerGrpcClient;
    private final AfterSalesGrpcClient afterSalesGrpcClient;
    private final OrderConfig orderConfig;
    private final MeterRegistry meterRegistry;

    public GrantPaymentWorker(GrantPaymentTaskRepository grantPaymentTaskRepository,
                              PaymentGrpcClient paymentGrpcClient,
                              OrderRepository orderRepository,
                              OrderEventPublisher orderEventPublisher,
                              io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient sellerGrpcClient,
                              AfterSalesGrpcClient afterSalesGrpcClient,
                              OrderConfig orderConfig,
                              MeterRegistry meterRegistry) {
        this.grantPaymentTaskRepository = grantPaymentTaskRepository;
        this.paymentGrpcClient = paymentGrpcClient;
        this.orderRepository = orderRepository;
        this.orderEventPublisher = orderEventPublisher;
        this.sellerGrpcClient = sellerGrpcClient;
        this.afterSalesGrpcClient = afterSalesGrpcClient;
        this.orderConfig = orderConfig;
        this.meterRegistry = meterRegistry;
    }

    @Scheduled(fixedDelay = 30000)
    public void execute() {
        List<GrantPaymentTaskEntity> tasks = grantPaymentTaskRepository.findPendingTasks(BATCH_SIZE);
        if (tasks.isEmpty()) {
            return;
        }

        log.info("GrantPaymentWorker.execute.start",
                "掃描到待處理撥款任務，count=" + tasks.size());

        for (GrantPaymentTaskEntity task : tasks) {
            processTask(task);
        }
    }

    private void processTask(GrantPaymentTaskEntity task) {
        int claimed = grantPaymentTaskRepository.claimTask(
                task.getTaskId(), DateTimeUtils.nowUtc().plusSeconds(CLAIM_LEASE_SEC));
        if (claimed == 0) {
            return;
        }

        String orderNo = task.getOrderNo();
        Long taskId = task.getTaskId();

        AfterSalesGrpcClient.PayoutHold hold = afterSalesGrpcClient.getPayoutHold(orderNo);
        if (hold.hold()) {
            deferForPayoutHold(task, hold);
            return;
        }

        try {
            GrantPaymentResponse response = paymentGrpcClient.grantPayment(orderNo);

            if (response.getCode() == 0) {
                int updated = grantPaymentTaskRepository.markGrantTaskDone(taskId);
                if (updated == 0) {
                    log.info("GrantPaymentWorker.processTask.doneSkip",
                            "標記成功時 task 已被他路徑變更，冪等 skip, orderNo=" + orderNo);
                    return;
                }
                log.info("GrantPaymentWorker.processTask.success",
                        "撥款指示成功", "orderNo", orderNo);

                try {
                    Long storeId = orderRepository.findStoreIdByOrderNo(orderNo);
                    Long notifySellerAccountId = 0L;
                    if (storeId != null) {
                        try {
                            notifySellerAccountId = sellerGrpcClient.resolvePrincipals(java.util.List.of(storeId))
                                    .principalOrZero(storeId, "store_id");
                        } catch (Exception resolveEx) {
                            log.error("GrantPaymentWorker.processTask.resolvePrincipalsForNotifyFailed",
                                    "store_id -> account_id 解析失敗，payout.completed 通知將帶 0，storeId=" + storeId, resolveEx);
                        }
                    }
                    var data = response.getData();
                    orderEventPublisher.publishPayoutCompleted(new PayoutCompletedPayload(
                            orderNo,
                            storeId != null ? String.valueOf(storeId) : "",
                            String.valueOf(notifySellerAccountId),
                            data != null ? data.getAmount() : "",
                            data != null ? data.getTradeNo() : "",
                            data != null ? data.getGrantedAt() : ""));
                } catch (Exception ex) {
                    log.error("GrantPaymentWorker.processTask.payoutNotifyFailed",
                            "撥款成功但 payout.completed 通知發送失敗, orderNo=" + orderNo, ex);
                }
            } else {
                String lastError = "code=" + response.getCode() + ", message=" + response.getMessage();
                int updated = grantPaymentTaskRepository.markGrantTaskManualIntervention(taskId, lastError);
                if (updated == 0) {
                    log.info("GrantPaymentWorker.processTask.bizErrorSkip",
                            "標記人工介入時 task 已被他路徑變更，冪等 skip, orderNo=" + orderNo);
                    return;
                }
                log.error("GrantPaymentWorker.processTask.bizError",
                        "撥款指示業務錯誤，轉人工介入，code=" + response.getCode()
                                + ", orderNo=" + orderNo);
            }
        } catch (Exception e) {
            handleRetry(task, e);
        }
    }

    private void deferForPayoutHold(GrantPaymentTaskEntity task, AfterSalesGrpcClient.PayoutHold hold) {
        LocalDateTime now = DateTimeUtils.nowUtc();
        boolean bounded = hold.holdUntil() != null;
        LocalDateTime nextEligibleAt = bounded
                ? hold.holdUntil()
                : now.plusSeconds(orderConfig.getPayoutHoldRecheckSeconds());
        String reason = "payout hold: reason=" + hold.reason()
                + ", until=" + (bounded ? hold.holdUntil() : "unbounded")
                + ", caseNo=" + (hold.caseNo() == null || hold.caseNo().isEmpty() ? "-" : hold.caseNo());

        int deferred = grantPaymentTaskRepository.deferForPayoutHold(
                task.getTaskId(), nextEligibleAt, reason);
        if (deferred == 0) {
            log.info("GrantPaymentWorker.payoutHold.deferSkip",
                    "推遲撥款時 task 已被他路徑變更，冪等 skip, orderNo=" + task.getOrderNo());
            return;
        }

        Counter.builder("hawkr_grant_payout_held")
                .description("撥款因售後/申訴資格未成立而被推遲的次數（backend#3262）")
                .tag("reason", hold.reason().name())
                .register(meterRegistry)
                .increment();

        if (bounded) {
            log.info("GrantPaymentWorker.payoutHold.appealWindow",
                    "申訴窗未關，推遲撥款至 " + nextEligibleAt + "，" + reason,
                    "orderNo", task.getOrderNo());
        } else {
            log.warn("GrantPaymentWorker.payoutHold.unbounded",
                    "撥款被無時間界 hold，推遲至 " + nextEligibleAt + " 重問，" + reason,
                    "orderNo", task.getOrderNo());
        }
    }

    private void handleRetry(GrantPaymentTaskEntity task, Exception e) {
        Long taskId = task.getTaskId();
        int retryCount = (task.getRetryCount() != null ? task.getRetryCount() : 0) + 1;
        int maxRetry = task.getMaxRetryCount() != null ? task.getMaxRetryCount() : OrderConstants.DEFAULT_MAX_RETRY_COUNT;

        if (retryCount >= maxRetry) {
            int updated = grantPaymentTaskRepository.markGrantTaskMaxRetryReached(
                    taskId, retryCount, "超過最大重試次數: " + e.getMessage());
            if (updated == 0) {
                log.info("GrantPaymentWorker.handleRetry.maxReachedSkip",
                        "排程人工介入時 task 已被他路徑變更，冪等 skip, orderNo=" + task.getOrderNo());
                return;
            }
            log.error("GrantPaymentWorker.handleRetry.maxReached",
                    "撥款任務超過最大重試次數，轉人工介入，orderNo=" + task.getOrderNo());
        } else {
            long delaySeconds = 30L * (1L << Math.min(retryCount - 1, 10));
            int updated = grantPaymentTaskRepository.markGrantTaskRetryScheduled(
                    taskId, retryCount,
                    DateTimeUtils.nowUtc().plusSeconds(delaySeconds),
                    e.getMessage());
            if (updated == 0) {
                log.info("GrantPaymentWorker.handleRetry.scheduledSkip",
                        "排程重試時 task 已被他路徑變更，冪等 skip, orderNo=" + task.getOrderNo());
                return;
            }
            log.error("GrantPaymentWorker.handleRetry.scheduled",
                    "撥款任務失敗，排程重試，retryCount=" + retryCount
                            + ", nextRetry=" + delaySeconds + "s, orderNo=" + task.getOrderNo());
        }
    }
}
