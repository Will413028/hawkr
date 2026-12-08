package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.order.repository.PaymentEventDedupRepository;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

@Component
public class PaymentDedupCleanupJob {
    private static final ObsLogger log = ObsLogger.forClass(PaymentDedupCleanupJob.class);

    private final PaymentEventDedupRepository dedupRepository;

    public PaymentDedupCleanupJob(PaymentEventDedupRepository dedupRepository) {
        this.dedupRepository = dedupRepository;
    }

    @Scheduled(cron = "0 0 3 * * ?")
    public void cleanup() {
        log.info("PaymentDedupCleanupJob.start", "開始清理過期冪等記錄");

        int deleted = dedupRepository.deleteExpired();

        log.info("PaymentDedupCleanupJob.done", "清理完成", "deletedCount", String.valueOf(deleted));
    }
}
