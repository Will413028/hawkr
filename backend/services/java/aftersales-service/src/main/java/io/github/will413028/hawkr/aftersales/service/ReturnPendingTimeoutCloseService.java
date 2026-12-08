package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditAction;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditActor;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.HashMap;
import java.util.Map;

@Service
public class ReturnPendingTimeoutCloseService {
    private static final ObsLogger log = ObsLogger.forClass(ReturnPendingTimeoutCloseService.class);

    private final AfterSaleCaseMapper caseMapper;
    private final AfterSaleAuditService auditService;
    private final AfterSalesEventPublisher eventPublisher;
    private final AfterSalesProperties properties;

    public ReturnPendingTimeoutCloseService(AfterSaleCaseMapper caseMapper,
                                             AfterSaleAuditService auditService,
                                             AfterSalesEventPublisher eventPublisher,
                                             AfterSalesProperties properties) {
        this.caseMapper = caseMapper;
        this.auditService = auditService;
        this.eventPublisher = eventPublisher;
        this.properties = properties;
    }

    @Transactional
    public boolean closeExpiredCase(AfterSaleCaseEntity entity, LocalDateTime now,
                                     EventPrincipals principals) {
        String caseNo = entity.getCaseNo();

        int affected = caseMapper.markReturnPendingTimeoutAutoClosed(caseNo, now);
        if (affected == 0) {
            log.info("ReturnPendingTimeoutCloseService.cas_skip",
                    "CAS affected=0（買家剛寄出或他路徑搶先）, caseNo=" + caseNo);
            return false;
        }

        int timeoutDays = properties.getReturnConfig().getTimeoutDays();
        LocalDateTime returnPendingAt = entity.getShipBackDeadlineAt() != null
                ? entity.getShipBackDeadlineAt().minusDays(timeoutDays)
                : null;
        Map<String, Object> auditDetail = new HashMap<>();
        auditDetail.put("shipBackDeadlineAt", entity.getShipBackDeadlineAt() != null
                ? entity.getShipBackDeadlineAt().toString() : null);
        auditDetail.put("returnPendingAt", returnPendingAt != null ? returnPendingAt.toString() : null);
        auditDetail.put("timeoutDays", timeoutDays);
        auditService.log(caseNo, null, null,
                AfterSaleAuditActor.SYSTEM.value(),
                AfterSaleAuditAction.RETURN_TIMEOUT_AUTO_CLOSED.value(),
                auditDetail);

        Map<String, Object> extraPayload = new HashMap<>();
        extraPayload.put("shipping_method", entity.getReturnShippingMethod());
        extraPayload.put("deadline_at", entity.getShipBackDeadlineAt() != null
                ? entity.getShipBackDeadlineAt().toString() : null);
        extraPayload.put("auto_complete_reason", "RETURN_PENDING_TIMEOUT");
        boolean published = eventPublisher.tryPublishCaseTransitionWithContext(
                AfterSalesEventType.CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT.value(),
                AfterSalesEventType.CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT.name(),
                caseNo,
                entity.getOrderNo(),
                entity.getBuyerId(),
                entity.getStoreId(),
                "system",
                extraPayload,
                principals);
        if (!published) {
            throw new EventPublishFailedException(
                    AfterSalesEventType.CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT.value(), caseNo);
        }

        log.info("ReturnPendingTimeoutCloseService.auto_closed",
                "待寄回逾時自動關案 20→33, caseNo=" + caseNo
                        + ", shipBackDeadlineAt=" + entity.getShipBackDeadlineAt());
        return true;
    }
}
