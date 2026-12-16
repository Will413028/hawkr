package io.github.will413028.hawkr.aftersales.scheduler;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.core.conditions.update.LambdaUpdateWrapper;
import io.github.will413028.hawkr.aftersales.config.AfterSalesConstants;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditActor;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditAction;
import io.github.will413028.hawkr.common.utils.code.AfterSaleEvidenceType;
import io.github.will413028.hawkr.common.utils.code.AfterSalePlatformDecisionOutcome;
import io.github.will413028.hawkr.common.utils.code.RefundStatus;
import io.github.will413028.hawkr.aftersales.entity.RefundTaskEntity;
import io.github.will413028.hawkr.aftersales.grpc.client.PaymentGrpcClient;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.mapper.RefundTaskMapper;
import io.github.will413028.hawkr.aftersales.mapper.SellerCancelRequestMapper;
import io.github.will413028.hawkr.aftersales.mq.AfterSalesEventPublisherImpl;
import io.github.will413028.hawkr.aftersales.service.AfterSaleAuditService;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.PaymentMethod;
import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import io.github.will413028.hawkr.common.utils.proto.ProtoConversionUtils;
import io.github.will413028.hawkr.payment.grpc.CreateRefundResponse;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Map;

@Component
public class RefundTaskWorker {
    private static final ObsLogger log = ObsLogger.forClass(RefundTaskWorker.class);

    private final RefundTaskMapper refundTaskMapper;
    private final AfterSaleCaseMapper caseMapper;
    private final SellerCancelRequestMapper cancelMapper;
    private final PaymentGrpcClient paymentGrpcClient;
    private final AfterSaleAuditService auditService;
    private final AfterSalesEventPublisherImpl eventPublisher;

    public RefundTaskWorker(RefundTaskMapper refundTaskMapper,
                             AfterSaleCaseMapper caseMapper,
                             SellerCancelRequestMapper cancelMapper,
                             PaymentGrpcClient paymentGrpcClient,
                             AfterSaleAuditService auditService,
                             AfterSalesEventPublisherImpl eventPublisher) {
        this.refundTaskMapper = refundTaskMapper;
        this.caseMapper = caseMapper;
        this.cancelMapper = cancelMapper;
        this.paymentGrpcClient = paymentGrpcClient;
        this.auditService = auditService;
        this.eventPublisher = eventPublisher;
    }

    private static final int CC_RETRY_LIMIT = 1;

    private static final long CC_RETRY_DELAY_SEC = 30L;

    static final long CLAIM_LEASE_SEC = 120L;

    @Scheduled(fixedDelayString = "${aftersales.refund.worker-interval-ms:10000}")
    public void processRefundTasks() {
        LocalDateTime now = DateTimeUtils.nowUtc();
        List<RefundTaskEntity> tasks = refundTaskMapper.selectList(
                new LambdaQueryWrapper<RefundTaskEntity>()
                        .and(outer -> outer
                                .nested(pending -> pending
                                        .eq(RefundTaskEntity::getStatus, WorkerTaskStatus.PENDING.value())
                                        .and(lease -> lease
                                                .isNull(RefundTaskEntity::getNextRetryTime)
                                                .or()
                                                .le(RefundTaskEntity::getNextRetryTime, now)))
                                .or(failed -> failed
                                        .eq(RefundTaskEntity::getStatus, WorkerTaskStatus.FAILED.value())
                                        .isNotNull(RefundTaskEntity::getNextRetryTime)
                                        .le(RefundTaskEntity::getNextRetryTime, now))
                                .or(processing -> processing
                                        .eq(RefundTaskEntity::getStatus, WorkerTaskStatus.PROCESSING.value())
                                        .and(lease -> lease
                                                .isNull(RefundTaskEntity::getNextRetryTime)
                                                .or()
                                                .le(RefundTaskEntity::getNextRetryTime, now))))
                        .last("LIMIT 10")
        );

        for (RefundTaskEntity task : tasks) {
            try {
                processTask(task);
            } catch (Exception e) {
                log.error("RefundTaskWorker.processTask.error",
                        "處理退款任務異常, refundTaskId=" + task.getId(), e);
            }
        }
    }

    private void processTask(RefundTaskEntity task) {
        Long taskId = task.getId();
        LocalDateTime now = DateTimeUtils.nowUtc();

        int claimed = refundTaskMapper.update(null,
                new LambdaUpdateWrapper<RefundTaskEntity>()
                        .eq(RefundTaskEntity::getId, taskId)
                        .and(status -> status
                                .in(RefundTaskEntity::getStatus,
                                        WorkerTaskStatus.PENDING.value(),
                                        WorkerTaskStatus.PROCESSING.value())
                                .or(failed -> failed
                                        .eq(RefundTaskEntity::getStatus, WorkerTaskStatus.FAILED.value())
                                        .isNotNull(RefundTaskEntity::getNextRetryTime)))
                        .and(lease -> lease
                                .isNull(RefundTaskEntity::getNextRetryTime)
                                .or()
                                .le(RefundTaskEntity::getNextRetryTime, now))
                        .set(RefundTaskEntity::getStatus, WorkerTaskStatus.PROCESSING.value())
                        .set(RefundTaskEntity::getNextRetryTime, now.plusSeconds(CLAIM_LEASE_SEC))
                        .set(RefundTaskEntity::getUpdatedAt, now)
        );
        if (claimed == 0) {
            return;
        }

        task = refundTaskMapper.selectById(taskId);

        String refundNo;
        if (task.getCaseNo() != null) {
            refundNo = task.getCaseNo() + "-" + task.getRetryCount();
        } else {
            refundNo = "C" + task.getCancelId() + "-" + task.getRetryCount();
        }

        if (PaymentMethod.ZERO_AMOUNT.value().equals(task.getPaymentMethod())) {
            log.info("RefundTaskWorker.zeroAmount.skip",
                    "零元訂單退款 step 自動完成（不呼叫 payment-service），refundTaskId=" + taskId);
            markTaskDoneAndAdvance(task, refundNo);
            return;
        }

        try {
            CreateRefundResponse resp = paymentGrpcClient.createRefund(
                    task.getTransactionId(),
                    ProtoConversionUtils.formatLong(task.getRefundAmount()),
                    "售後退款",
                    refundNo
            );

            if (resp.getCode() == 0) {
                markTaskDoneAndAdvance(task, refundNo);
            } else {
                handleRefundFailure(task, refundNo,
                        "Payment 回報錯誤: code=" + resp.getCode() + ", msg=" + resp.getMessage(),
                        resp.getData().getProviderStatus(), resp.getData().getProviderMessage());
            }
        } catch (Exception e) {
            handleRefundFailure(task, refundNo, "呼叫 Payment Service 異常: " + e.getMessage(), null, null);
        }
    }

    private void markTaskDoneAndAdvance(RefundTaskEntity task, String refundNo) {
        Long taskId = task.getId();
        refundTaskMapper.update(null,
                new LambdaUpdateWrapper<RefundTaskEntity>()
                        .eq(RefundTaskEntity::getId, taskId)
                        .set(RefundTaskEntity::getStatus, WorkerTaskStatus.DONE.value())
                        .set(RefundTaskEntity::getExternalRefId, refundNo)
                        .set(RefundTaskEntity::getUpdatedAt, DateTimeUtils.nowUtc()));
        task.setStatus(WorkerTaskStatus.DONE.value());
        task.setExternalRefId(refundNo);

        closeParentEntity(task);
        publishRefundCompletedEvent(task, refundNo);

        auditService.log(task.getCaseNo(), task.getCancelId(), null, AfterSaleAuditActor.SYSTEM.value(),
                AfterSaleAuditAction.REFUND_SUCCEEDED.value(),
                Map.of("refundTaskId", taskId, "refundNo", refundNo));

        log.info("RefundTaskWorker.success",
                "退款成功, refundTaskId=" + taskId, "refundNo", refundNo);
    }

    private void handleRefundFailure(RefundTaskEntity task, String refundNo, String errorMsg,
                                     String providerStatus, String providerMessage) {
        int currentRetry = task.getRetryCount();
        Long taskId = task.getId();
        LocalDateTime now = DateTimeUtils.nowUtc();

        if (currentRetry < CC_RETRY_LIMIT) {
            int newRetryCount = currentRetry + 1;
            LocalDateTime nextRetry = now.plusSeconds(CC_RETRY_DELAY_SEC);
            refundTaskMapper.update(null,
                    new LambdaUpdateWrapper<RefundTaskEntity>()
                            .eq(RefundTaskEntity::getId, taskId)
                            .set(RefundTaskEntity::getStatus, WorkerTaskStatus.FAILED.value())
                            .set(RefundTaskEntity::getExternalRefId, refundNo)
                            .set(RefundTaskEntity::getLastError, errorMsg)
                            .set(providerStatus != null, RefundTaskEntity::getProviderStatus, providerStatus)
                            .set(providerMessage != null, RefundTaskEntity::getProviderMessage, providerMessage)
                            .set(RefundTaskEntity::getRetryCount, newRetryCount)
                            .set(RefundTaskEntity::getNextRetryTime, nextRetry)
                            .set(RefundTaskEntity::getUpdatedAt, now));

            auditService.log(task.getCaseNo(), task.getCancelId(), null, AfterSaleAuditActor.SYSTEM.value(),
                    AfterSaleAuditAction.REFUND_FAILED.value(),
                    Map.of("refundTaskId", taskId, "retryCount", newRetryCount,
                            "nextRetryTime", nextRetry.toString(), "error", errorMsg,
                            "finalFailed", false));

            log.warn("RefundTaskWorker.failed.willRetry",
                    "退款失敗，排隊重試, retryCount=" + newRetryCount + ", nextRetry=" + nextRetry,
                    "refundTaskId", String.valueOf(taskId));
        } else {
            refundTaskMapper.update(null,
                    new LambdaUpdateWrapper<RefundTaskEntity>()
                            .eq(RefundTaskEntity::getId, taskId)
                            .set(RefundTaskEntity::getStatus, WorkerTaskStatus.FAILED.value())
                            .set(RefundTaskEntity::getExternalRefId, refundNo)
                            .set(RefundTaskEntity::getLastError, errorMsg)
                            .set(providerStatus != null, RefundTaskEntity::getProviderStatus, providerStatus)
                            .set(providerMessage != null, RefundTaskEntity::getProviderMessage, providerMessage)
                            .set(RefundTaskEntity::getNextRetryTime, null)
                            .set(RefundTaskEntity::getUpdatedAt, now));

            auditService.log(task.getCaseNo(), task.getCancelId(), null, AfterSaleAuditActor.SYSTEM.value(),
                    AfterSaleAuditAction.REFUND_FAILED.value(),
                    Map.of("refundTaskId", taskId, "retryCount", currentRetry,
                            "error", errorMsg, "finalFailed", true));

            log.warn("RefundTaskWorker.failed.finalFailed",
                    "退款最終失敗（超過 retry 上限），進異常清單, retryCount=" + currentRetry,
                    "refundTaskId", String.valueOf(taskId));
        }
    }

    private void closeParentEntity(RefundTaskEntity task) {
        if (task.getCaseNo() != null) {
            caseMapper.closeIfNotClosed(task.getCaseNo(), DateTimeUtils.nowUtc());
        } else if (task.getCancelId() != null) {
            cancelMapper.completeIfNotCompleted(task.getCancelId());
        }
    }

    private void publishRefundCompletedEvent(RefundTaskEntity task, String refundNo) {
        if (task.getCaseNo() != null) {
            AfterSalePlatformDecisionOutcome outcome = AfterSalePlatformDecisionOutcome.fromValue(
                    task.getRefundOutcome());
            Long storeId = caseMapper.findStoreIdByCaseNo(task.getCaseNo());
            Long buyerId = caseMapper.findBuyerIdByCaseNo(task.getCaseNo());
            eventPublisher.publishRefundCompleted(
                    task.getCaseNo(), task.getOrderNo(), storeId, buyerId,
                    outcome, task.getRefundAmount(),
                    task.getPaymentMethod(), refundNo);
        } else if (task.getCancelId() != null) {
            eventPublisher.publishCancelCompleted(task.getOrderNo(), task.getCancelId());
        }
    }
}
