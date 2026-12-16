package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.AutoRefundTaskEntity;
import io.github.will413028.hawkr.order.grpc.client.PaymentGrpcClient;
import io.github.will413028.hawkr.order.repository.AutoRefundTaskRepository;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.List;

@Component
public class AutoRefundWorker {
    private static final ObsLogger log = ObsLogger.forClass(AutoRefundWorker.class);
    private static final int BATCH_SIZE = 20;

    static final long CLAIM_LEASE_SEC = 120L;

    private final AutoRefundTaskRepository autoRefundTaskRepository;
    private final PaymentGrpcClient paymentGrpcClient;
    private final AutoRefundTxHandler autoRefundTxHandler;

    public AutoRefundWorker(AutoRefundTaskRepository autoRefundTaskRepository,
                            PaymentGrpcClient paymentGrpcClient,
                            AutoRefundTxHandler autoRefundTxHandler) {
        this.autoRefundTaskRepository = autoRefundTaskRepository;
        this.paymentGrpcClient = paymentGrpcClient;
        this.autoRefundTxHandler = autoRefundTxHandler;
    }

    @Scheduled(fixedDelay = 30000, initialDelay = 15000)
    public void process() {
        List<AutoRefundTaskEntity> tasks = autoRefundTaskRepository.findRetryable(BATCH_SIZE);
        for (AutoRefundTaskEntity task : tasks) {
            processTask(task);
        }
    }

    private void processTask(AutoRefundTaskEntity task) {
        if (task.getRetryCount() >= task.getMaxRetryCount()) {
            autoRefundTaskRepository.markManualIntervention(task.getTaskId());
            log.info("AutoRefundWorker.manualIntervention", "超過最大重試次數，轉人工處理",
                    "taskId", String.valueOf(task.getTaskId()));
            return;
        }

        int claimed = autoRefundTaskRepository.claimTask(
                task.getTaskId(), DateTimeUtils.nowUtc().plusSeconds(CLAIM_LEASE_SEC));
        if (claimed == 0) {
            return;
        }

        log.info("AutoRefundWorker.process.start",
                "處理自動退款: taskId=" + task.getTaskId() + ", orderNo=" + task.getOrderNo());

        try {
            String reason = "訂單取消自動退款: " + task.getOrderNo();
            String refundNo = paymentGrpcClient.createRefund(
                    task.getTransactionId(), task.getAmount(), reason,
                    "AUTO:" + task.getOrderNo() + ":" + task.getTransactionId());

            autoRefundTxHandler.completeAutoRefund(task, refundNo);
            log.info("AutoRefundWorker.process.done",
                    "自動退款完成: taskId=" + task.getTaskId() + ", refundNo=" + refundNo);
        } catch (Exception e) {
            log.error("AutoRefundWorker.process.error", "自動退款失敗", e);
            int retryDelay = calculateRetryDelay(task.getRetryCount());
            autoRefundTaskRepository.updateFailed(
                    task.getTaskId(),
                    OrderConstants.TASK_STATUS_FAILED,
                    e.getMessage(),
                    retryDelay
            );
        }
    }

    private int calculateRetryDelay(int retryCount) {
        return Math.min(60 * (1 << Math.min(retryCount, 6)), 3600);
    }
}
