package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.CartCleanupRetryTaskEntity;
import io.github.will413028.hawkr.order.grpc.client.CartGrpcClient;
import io.github.will413028.hawkr.order.repository.CartCleanupRetryTaskRepository;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.List;

@Component
public class CartCleanupRetryWorker {
    private static final ObsLogger log = ObsLogger.forClass(CartCleanupRetryWorker.class);
    private static final int BATCH_SIZE = 20;

    static final long CLAIM_LEASE_SEC = 90L;

    private final CartCleanupRetryTaskRepository cartCleanupRetryTaskRepository;
    private final CartGrpcClient cartGrpcClient;

    public CartCleanupRetryWorker(CartCleanupRetryTaskRepository cartCleanupRetryTaskRepository,
                                  CartGrpcClient cartGrpcClient) {
        this.cartCleanupRetryTaskRepository = cartCleanupRetryTaskRepository;
        this.cartGrpcClient = cartGrpcClient;
    }

    @Scheduled(fixedDelay = 30000, initialDelay = 25000)
    public void process() {
        List<CartCleanupRetryTaskEntity> tasks = cartCleanupRetryTaskRepository.findRetryable(BATCH_SIZE);
        for (CartCleanupRetryTaskEntity task : tasks) {
            processTask(task);
        }
    }

    private void processTask(CartCleanupRetryTaskEntity task) {
        if (task.getRetryCount() >= task.getMaxRetryCount()) {
            cartCleanupRetryTaskRepository.markManualIntervention(task.getTaskId());
            log.info("CartCleanupRetryWorker.manualIntervention", "超過最大重試次數，轉人工處理",
                    "taskId", String.valueOf(task.getTaskId()));
            return;
        }

        int claimed = cartCleanupRetryTaskRepository.claimTask(
                task.getTaskId(), DateTimeUtils.nowUtc().plusSeconds(CLAIM_LEASE_SEC));
        if (claimed == 0) {
            return;
        }

        log.info("CartCleanupRetryWorker.process.start", "清理購物車",
                "taskId", String.valueOf(task.getTaskId()));

        try {
            cartGrpcClient.removeItemsByCheckoutId(task.getBuyerId(), task.getCheckoutId());

            cartCleanupRetryTaskRepository.markDone(task.getTaskId());
            log.info("CartCleanupRetryWorker.process.done", "購物車清理成功",
                    "taskId", String.valueOf(task.getTaskId()));
        } catch (Exception e) {
            log.error("CartCleanupRetryWorker.process.error", "購物車清理失敗，將重試", e);
            int retryDelay = calculateRetryDelay(task.getRetryCount());
            cartCleanupRetryTaskRepository.updateFailed(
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
