package io.github.will413028.hawkr.aftersales.service;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditActor;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditAction;
import io.github.will413028.hawkr.common.utils.code.AfterSaleEvidenceType;
import io.github.will413028.hawkr.common.utils.code.AfterSalePlatformDecisionOutcome;
import io.github.will413028.hawkr.common.utils.code.AfterSaleResolutionType;
import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleResolutionEntity;
import io.github.will413028.hawkr.aftersales.entity.RefundTaskEntity;
import io.github.will413028.hawkr.aftersales.exception.AfterSalesBusinessException;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleResolutionMapper;
import io.github.will413028.hawkr.aftersales.mapper.RefundTaskMapper;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

@Service
@RequiredArgsConstructor
public class ReturnReceiptService {
    private static final ObsLogger log = ObsLogger.forClass(ReturnReceiptService.class);

    private final AfterSaleCaseMapper caseMapper;
    private final AfterSaleResolutionMapper resolutionMapper;
    private final RefundTaskMapper refundTaskMapper;
    private final AfterSaleAuditService auditService;
    private final AfterSalesProperties properties;
    private final AfterSalesEventPublisher afterSalesEventPublisher;
    private final EvidenceService evidenceService;
    private final AfterSaleCaseService caseService;

    private static final Set<String> ADMIN_FORCE_ALLOWED_STATUSES = Set.of(
            AfterSaleCaseStatus.RETURN_PENDING.value(),
            AfterSaleCaseStatus.RETURN_SHIPPING.value(),
            AfterSaleCaseStatus.RETURN_AT_STORE.value(),
            AfterSaleCaseStatus.RETURN_DELIVERED.value(),
            AfterSaleCaseStatus.RETURN_FAILED.value()
    );

    public EventPrincipals resolvePrincipalsForCaseStrict(String caseNo) {
        AfterSaleCaseEntity caseEntity = loadCase(caseNo);
        return afterSalesEventPublisher.resolveEventPrincipals(
                caseEntity.getStoreId(), caseEntity.getBuyerId());
    }

    public EventPrincipals resolvePrincipalsForCaseBestEffort(String caseNo) {
        AfterSaleCaseEntity caseEntity = loadCase(caseNo);
        return afterSalesEventPublisher.resolveEventPrincipalsBestEffort(
                caseEntity.getStoreId(), caseEntity.getBuyerId());
    }

    @Transactional
    public void confirmReceipt(Long storeId, String caseNo,
                                Long actualRefundAmount, String deductionReason,
                                List<String> inspectionPhotoTokens, String inspectionNote,
                                EventPrincipals principals) {
        AfterSaleCaseEntity caseEntity = loadCase(caseNo);
        if (!caseEntity.getStoreId().equals(storeId)) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_NOT_OWNER);
        }

        caseService.assertNotUnderAppeal(caseEntity);

        if (!AfterSaleCaseStatus.RETURN_DELIVERED.value().equals(caseEntity.getStatus())) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_INVALID_STATUS);
        }

        Long originalRefundAmount = loadOriginalRefundAmount(caseNo);

        Long finalRefundAmount = originalRefundAmount;
        boolean hasDeduction = false;
        if (actualRefundAmount != null) {
            validateActualRefundAmount(actualRefundAmount, originalRefundAmount, deductionReason);
            finalRefundAmount = actualRefundAmount;
            hasDeduction = actualRefundAmount < originalRefundAmount;
        }

        evidenceService.finalizeAndInsert(caseNo, storeId, inspectionPhotoTokens,
                AfterSaleEvidenceType.INSPECTION_PHOTO.value());

        if (caseMapper.markReturnReceived(caseNo) == 0) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_INVALID_STATUS);
        }

        if (hasDeduction) {
            insertInspectionDeduction(caseNo, finalRefundAmount, deductionReason, inspectionNote, storeId);
        }

        AfterSalePlatformDecisionOutcome outcome = hasDeduction
                ? AfterSalePlatformDecisionOutcome.PARTIAL_REFUND
                : AfterSalePlatformDecisionOutcome.FULL_REFUND;
        String refundTaskId = createRefundTaskAndAdvanceStatus(caseEntity, finalRefundAmount, outcome);

        Map<String, Object> auditExtra = baseAuditExtra(originalRefundAmount, finalRefundAmount, hasDeduction,
                deductionReason, inspectionPhotoTokens, caseEntity);
        auditService.log(caseNo, null, storeId, AfterSaleAuditActor.SELLER.value(),
                AfterSaleAuditAction.CONFIRM_RETURN_RECEIPT.value(), auditExtra);

        log.info("ReturnReceiptService.confirmReceipt.success",
                "賣家確認收貨完成, finalRefundAmount=" + finalRefundAmount
                        + ", hasDeduction=" + hasDeduction, "caseNo", caseNo);

        afterSalesEventPublisher.tryPublishCaseTransitionWithContext(
                AfterSalesEventType.CASE_RETURN_RECEIVED.value(),
                MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_RECEIVED,
                caseNo, caseEntity.getOrderNo(),
                caseEntity.getBuyerId(), caseEntity.getStoreId(),
                "seller", null, principals);
    }

    @Transactional
    public boolean autoConfirmReceipt(String caseNo, EventPrincipals principals) {
        AfterSaleCaseEntity caseEntity = loadCase(caseNo);

        if (!AfterSaleCaseStatus.RETURN_DELIVERED.value().equals(caseEntity.getStatus())) {
            log.info("ReturnReceiptService.autoConfirmReceipt.skipped.notDelivered",
                    "case 已不在 RETURN_DELIVERED(27)，skip; status=" + caseEntity.getStatus(),
                    "caseNo", caseNo);
            return false;
        }

        Long originalRefundAmount = loadOriginalRefundAmount(caseNo);
        java.time.LocalDateTime now = io.github.will413028.hawkr.common.utils.DateTimeUtils.nowUtc();

        if (caseMapper.markAutoCompletedFromDelivered(caseNo, now) == 0) {
            log.info("ReturnReceiptService.autoConfirmReceipt.skipped.raceLost",
                    "賣家搶先手動 confirm 或 Admin 強制完成，scheduler skip", "caseNo", caseNo);
            return false;
        }

        String refundTaskId = createRefundTaskAndAdvanceStatus(caseEntity, originalRefundAmount,
                AfterSalePlatformDecisionOutcome.FULL_REFUND);

        Map<String, Object> auditExtra = new HashMap<>();
        auditExtra.put("finalRefundAmount", originalRefundAmount);
        auditExtra.put("autoConfirmAt", caseEntity.getAutoConfirmAt() != null ? caseEntity.getAutoConfirmAt().toString() : null);
        auditExtra.put("returnDeliveredAt", caseEntity.getReturnDeliveredAt() != null ? caseEntity.getReturnDeliveredAt().toString() : null);
        auditExtra.put("refundTaskId", refundTaskId);
        auditService.log(caseNo, null, null, AfterSaleAuditActor.SYSTEM.value(),
                AfterSaleAuditAction.AUTO_CONFIRM_RECEIPT.value(), auditExtra);

        log.info("ReturnReceiptService.autoConfirmReceipt.success",
                "scheduler 自動確認收貨 (status=32, CONFIRM_RECEIPT_TIMEOUT), refundAmount=" + originalRefundAmount, "caseNo", caseNo);

        Map<String, Object> extra = new HashMap<>();
        extra.put("shipping_method", caseEntity.getReturnShippingMethod());
        extra.put("deadline_at", caseEntity.getAutoConfirmAt() != null ? caseEntity.getAutoConfirmAt().toString() : null);

        boolean published = afterSalesEventPublisher.tryPublishCaseTransitionWithContext(
                AfterSalesEventType.CASE_AUTO_COMPLETED_CONFIRM_RECEIPT_TIMEOUT.value(),
                MqConstants.EVENT_TYPE_AFTERSALES_CASE_AUTO_COMPLETED_CONFIRM_RECEIPT_TIMEOUT,
                caseNo, caseEntity.getOrderNo(),
                caseEntity.getBuyerId(), caseEntity.getStoreId(),
                "system", extra, principals);
        if (!published) {
            throw new EventPublishFailedException(
                    AfterSalesEventType.CASE_AUTO_COMPLETED_CONFIRM_RECEIPT_TIMEOUT.value(), caseNo);
        }
        return true;
    }

    @Transactional
    public boolean autoCompleteFromAtStore(String caseNo, EventPrincipals principals) {
        AfterSaleCaseEntity caseEntity = loadCase(caseNo);

        if (!AfterSaleCaseStatus.RETURN_AT_STORE.value().equals(caseEntity.getStatus())) {
            log.info("ReturnReceiptService.autoCompleteFromAtStore.skipped.notAtStore",
                    "case 已不在 RETURN_AT_STORE(26)，skip; status=" + caseEntity.getStatus(),
                    "caseNo", caseNo);
            return false;
        }

        Long originalRefundAmount = loadOriginalRefundAmount(caseNo);
        java.time.LocalDateTime now = io.github.will413028.hawkr.common.utils.DateTimeUtils.nowUtc();

        if (caseMapper.markAutoCompletedFromAtStore(caseNo, now) == 0) {
            log.info("ReturnReceiptService.autoCompleteFromAtStore.skipped.raceLost",
                    "賣家剛從超商取貨或 Admin 強制完成，scheduler skip", "caseNo", caseNo);
            return false;
        }

        String refundTaskId = createRefundTaskAndAdvanceStatus(caseEntity, originalRefundAmount,
                AfterSalePlatformDecisionOutcome.FULL_REFUND);

        Map<String, Object> auditExtra = new HashMap<>();
        auditExtra.put("finalRefundAmount", originalRefundAmount);
        auditExtra.put("storePickupDeadlineAt",
                caseEntity.getStorePickupDeadlineAt() != null ? caseEntity.getStorePickupDeadlineAt().toString() : null);
        auditExtra.put("storeArrivedAt",
                caseEntity.getStoreArrivedAt() != null ? caseEntity.getStoreArrivedAt().toString() : null);
        auditExtra.put("refundTaskId", refundTaskId);
        auditService.log(caseNo, null, null, AfterSaleAuditActor.SYSTEM.value(),
                AfterSaleAuditAction.AUTO_CONFIRM_RECEIPT.value(), auditExtra);

        log.info("ReturnReceiptService.autoCompleteFromAtStore.success",
                "scheduler 自動完成 (status=31, STORE_PICKUP_TIMEOUT), refundAmount=" + originalRefundAmount, "caseNo", caseNo);

        Map<String, Object> extra = new HashMap<>();
        extra.put("shipping_method", caseEntity.getReturnShippingMethod());
        extra.put("deadline_at",
                caseEntity.getStorePickupDeadlineAt() != null ? caseEntity.getStorePickupDeadlineAt().toString() : null);

        boolean published = afterSalesEventPublisher.tryPublishCaseTransitionWithContext(
                AfterSalesEventType.CASE_AUTO_COMPLETED_STORE_PICKUP_TIMEOUT.value(),
                MqConstants.EVENT_TYPE_AFTERSALES_CASE_AUTO_COMPLETED_STORE_PICKUP_TIMEOUT,
                caseNo, caseEntity.getOrderNo(),
                caseEntity.getBuyerId(), caseEntity.getStoreId(),
                "system", extra, principals);
        if (!published) {
            throw new EventPublishFailedException(
                    AfterSalesEventType.CASE_AUTO_COMPLETED_STORE_PICKUP_TIMEOUT.value(), caseNo);
        }
        return true;
    }

    @Transactional
    public ForceConfirmResult forceConfirmReceiptByAdmin(Long adminAccountId, String caseNo, String reason,
                                                          Long actualRefundAmount, String deductionReason,
                                                          EventPrincipals principals) {
        AfterSaleCaseEntity caseEntity = loadCase(caseNo);
        String priorStatus = caseEntity.getStatus();

        if (!ADMIN_FORCE_ALLOWED_STATUSES.contains(priorStatus)) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_INVALID_STATUS);
        }

        Long originalRefundAmount = loadOriginalRefundAmount(caseNo);

        Long finalRefundAmount = originalRefundAmount;
        boolean hasDeduction = false;
        if (actualRefundAmount != null) {
            validateActualRefundAmount(actualRefundAmount, originalRefundAmount, deductionReason);
            finalRefundAmount = actualRefundAmount;
            hasDeduction = actualRefundAmount < originalRefundAmount;
        }

        if (caseMapper.markReturnReceivedByAdmin(caseNo) == 0) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_INVALID_STATUS);
        }

        if (hasDeduction) {
            insertInspectionDeduction(caseNo, finalRefundAmount, deductionReason, null, adminAccountId);
        }

        AfterSalePlatformDecisionOutcome outcome = hasDeduction
                ? AfterSalePlatformDecisionOutcome.PARTIAL_REFUND
                : AfterSalePlatformDecisionOutcome.FULL_REFUND;
        String refundTaskId = createRefundTaskAndAdvanceStatus(caseEntity, finalRefundAmount, outcome);

        Map<String, Object> auditExtra = new HashMap<>();
        auditExtra.put("reason", reason);
        auditExtra.put("priorStatus", priorStatus);
        auditExtra.put("originalRefundAmount", originalRefundAmount);
        auditExtra.put("finalRefundAmount", finalRefundAmount);
        auditExtra.put("hasDeduction", hasDeduction);
        auditExtra.put("refundTaskId", refundTaskId);
        auditService.log(caseNo, null, adminAccountId, AfterSaleAuditActor.ADMIN.value(),
                AfterSaleAuditAction.FORCE_CONFIRM_RECEIPT.value(), auditExtra);

        log.info("ReturnReceiptService.forceConfirmReceiptByAdmin.success",
                "Admin 強制確認收貨, priorStatus=" + priorStatus
                        + ", finalRefundAmount=" + finalRefundAmount, "caseNo", caseNo);

        afterSalesEventPublisher.tryPublishCaseTransitionWithContext(
                AfterSalesEventType.CASE_RETURN_RECEIVED.value(),
                MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_RECEIVED,
                caseNo, caseEntity.getOrderNo(),
                caseEntity.getBuyerId(), caseEntity.getStoreId(),
                "admin", null, principals);

        return new ForceConfirmResult(caseNo, priorStatus, refundTaskId, finalRefundAmount);
    }

    public record ForceConfirmResult(String caseNo, String priorStatus,
                                      String refundTaskId, Long finalRefundAmount) {}

    private AfterSaleCaseEntity loadCase(String caseNo) {
        AfterSaleCaseEntity caseEntity = caseMapper.selectOne(
                new LambdaQueryWrapper<AfterSaleCaseEntity>()
                        .eq(AfterSaleCaseEntity::getCaseNo, caseNo)
        );
        if (caseEntity == null) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_NOT_FOUND);
        }
        return caseEntity;
    }

    private Long loadOriginalRefundAmount(String caseNo) {
        AfterSaleResolutionEntity resolution = resolutionMapper.selectOne(
                new LambdaQueryWrapper<AfterSaleResolutionEntity>()
                        .eq(AfterSaleResolutionEntity::getCaseNo, caseNo)
                        .orderByDesc(AfterSaleResolutionEntity::getCreatedAt)
                        .last("LIMIT 1")
        );
        if (resolution == null || resolution.getRefundAmount() == null) {
            log.error("ReturnReceiptService.loadOriginalRefundAmount.noResolution",
                    "找不到決議記錄", "caseNo", caseNo);
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_NOT_FOUND);
        }
        return resolution.getRefundAmount();
    }

    private void validateActualRefundAmount(Long actualRefundAmount, Long originalRefundAmount,
                                             String deductionReason) {
        if (actualRefundAmount <= 0) {
            throw new AfterSalesBusinessException(GrpcResponseCode.INVALID_PARAM);
        }
        if (actualRefundAmount > originalRefundAmount) {
            throw new AfterSalesBusinessException(GrpcResponseCode.REFUND_AMOUNT_EXCEEDED);
        }
        if (actualRefundAmount < originalRefundAmount) {
            if (deductionReason == null || deductionReason.isBlank()) {
                throw new AfterSalesBusinessException(GrpcResponseCode.INVALID_PARAM);
            }
        }
    }

    private void insertInspectionDeduction(String caseNo, Long finalRefundAmount,
                                            String deductionReason, String inspectionNote, Long resolvedBy) {
        AfterSaleResolutionEntity inspection = new AfterSaleResolutionEntity();
        inspection.setId(TsidUtil.generate());
        inspection.setCaseNo(caseNo);
        inspection.setResolutionType(AfterSaleResolutionType.INSPECTION_DEDUCTION.value());
        inspection.setRefundAmount(finalRefundAmount);
        inspection.setDeductionReason(deductionReason);
        inspection.setInspectionNote(inspectionNote);
        inspection.setResolvedBy(resolvedBy);
        resolutionMapper.insert(inspection);
    }

    private String createRefundTaskAndAdvanceStatus(AfterSaleCaseEntity caseEntity, Long finalRefundAmount,
                                                     AfterSalePlatformDecisionOutcome outcome) {
        String caseNo = caseEntity.getCaseNo();
        RefundTaskEntity refundTask = new RefundTaskEntity();
        Long tsid = TsidUtil.generate();
        refundTask.setId(tsid);
        refundTask.setCaseNo(caseNo);
        refundTask.setOrderNo(caseEntity.getOrderNo());
        refundTask.setTransactionId(caseEntity.getTransactionId());
        refundTask.setRefundAmount(finalRefundAmount);
        refundTask.setPaymentMethod(caseEntity.getPaymentMethod());
        refundTask.setRefundOutcome(outcome.value());
        refundTask.setStatus(WorkerTaskStatus.PENDING.value());
        refundTask.setRetryCount(0);
        refundTask.setMaxRetryCount(properties.getRefund().getMaxRetryCount());
        refundTaskMapper.insert(refundTask);

        if (caseMapper.markRefundProcessingFromReceived(caseNo) == 0) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_INVALID_STATUS);
        }

        return String.valueOf(tsid);
    }

    private Map<String, Object> baseAuditExtra(Long originalRefundAmount, Long finalRefundAmount,
                                                boolean hasDeduction, String deductionReason,
                                                List<String> inspectionPhotoTokens,
                                                AfterSaleCaseEntity caseEntity) {
        Map<String, Object> extra = new HashMap<>();
        extra.put("originalRefundAmount", originalRefundAmount);
        extra.put("actualRefundAmount", finalRefundAmount);
        extra.put("hasDeduction", hasDeduction);
        extra.put("deductionReason", hasDeduction ? deductionReason : null);
        extra.put("inspectionPhotoCount",
                inspectionPhotoTokens == null ? 0 : inspectionPhotoTokens.size());
        return extra;
    }
}
