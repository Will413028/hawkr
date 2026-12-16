package io.github.will413028.hawkr.aftersales.scheduler;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import io.github.will413028.hawkr.aftersales.entity.RefundTaskEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.mapper.RefundTaskMapper;
import io.github.will413028.hawkr.aftersales.mq.AfterSalesEventPublisherImpl;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AfterSalePlatformDecisionOutcome;
import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;

import java.util.List;

@Component
public class RefundSyncWorker {
    private static final ObsLogger log = ObsLogger.forClass(RefundSyncWorker.class);

    private static final long RESYNC_LEASE_HOURS = 3L;

    private final RefundTaskMapper refundTaskMapper;
    private final AfterSaleCaseMapper caseMapper;
    private final AfterSalesEventPublisherImpl eventPublisher;

    public RefundSyncWorker(RefundTaskMapper refundTaskMapper,
                             AfterSaleCaseMapper caseMapper,
                             AfterSalesEventPublisherImpl eventPublisher) {
        this.refundTaskMapper = refundTaskMapper;
        this.caseMapper = caseMapper;
        this.eventPublisher = eventPublisher;
    }

    @Scheduled(cron = "0 30 * * * ?")
    public void syncRefundEvents() {
        var now = DateTimeUtils.nowUtc();
        var cutoff = now.minusHours(1);

        List<RefundTaskEntity> tasks = refundTaskMapper.selectList(
                new LambdaQueryWrapper<RefundTaskEntity>()
                        .eq(RefundTaskEntity::getStatus, WorkerTaskStatus.DONE.value())
                        .lt(RefundTaskEntity::getUpdatedAt, cutoff)
                        .and(lease -> lease
                                .isNull(RefundTaskEntity::getResyncAt)
                                .or()
                                .le(RefundTaskEntity::getResyncAt, now))
                        .last("LIMIT 50")
        );

        if (tasks.isEmpty()) {
            return;
        }

        log.info("RefundSyncWorker.found",
                "發現 " + tasks.size() + " 筆可能遺漏通知的退款任務");

        for (RefundTaskEntity task : tasks) {
            try {
                var leaseUntil = DateTimeUtils.nowUtc().plusHours(RESYNC_LEASE_HOURS);
                int claimed = refundTaskMapper.claimForResync(
                        task.getId(), WorkerTaskStatus.DONE.value(), now, leaseUntil);
                if (claimed == 0) {
                    log.info("RefundSyncWorker.claim_skip",
                            "租約由他人持有，skip, refundTaskId=" + task.getId());
                    continue;
                }

                if (task.getCaseNo() != null) {
                    AfterSalePlatformDecisionOutcome outcome = AfterSalePlatformDecisionOutcome.fromValue(
                            task.getRefundOutcome());
                    Long storeId = caseMapper.findStoreIdByCaseNo(task.getCaseNo());
                    Long buyerId = caseMapper.findBuyerIdByCaseNo(task.getCaseNo());
                    eventPublisher.publishRefundCompleted(
                            task.getCaseNo(),
                            task.getOrderNo(),
                            storeId,
                            buyerId,
                            outcome,
                            task.getRefundAmount(),
                            task.getPaymentMethod(),
                            task.getExternalRefId()
                    );
                } else if (task.getCancelId() != null) {
                    eventPublisher.publishCancelCompleted(
                            task.getOrderNo(),
                            task.getCancelId()
                    );
                }

                log.info("RefundSyncWorker.republished",
                        "重新發佈退款事件, refundTaskId=" + task.getId(), "orderNo", task.getOrderNo());
            } catch (Exception e) {
                log.error("RefundSyncWorker.error",
                        "重新發佈退款事件失敗, refundTaskId=" + task.getId(), e);
            }
        }
    }
}
