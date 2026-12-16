package io.github.will413028.hawkr.aftersales.scheduler;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties.TimeoutPolicy;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.service.AfterSalesEventPublisher;
import io.github.will413028.hawkr.aftersales.service.CaseAutoRejectService;
import io.github.will413028.hawkr.aftersales.service.CaseEscalationService;
import io.github.will413028.hawkr.aftersales.service.EventPrincipals;
import io.github.will413028.hawkr.aftersales.service.PrincipalResolutionFailedException;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.LocalDateTime;
import java.util.List;

@Component
public class CaseProcessTimeoutWorker {
    private static final ObsLogger log = ObsLogger.forClass(CaseProcessTimeoutWorker.class);

    private static final int BATCH_LIMIT = 200;

    private final AfterSaleCaseMapper caseMapper;
    private final CaseAutoRejectService autoRejectService;
    private final CaseEscalationService escalationService;
    private final AfterSalesProperties properties;
    private final AfterSalesEventPublisher eventPublisher;

    public CaseProcessTimeoutWorker(AfterSaleCaseMapper caseMapper,
                                     CaseAutoRejectService autoRejectService,
                                     CaseEscalationService escalationService,
                                     AfterSalesProperties properties,
                                     AfterSalesEventPublisher eventPublisher) {
        this.caseMapper = caseMapper;
        this.autoRejectService = autoRejectService;
        this.escalationService = escalationService;
        this.properties = properties;
        this.eventPublisher = eventPublisher;
    }

    @Scheduled(fixedDelay = 60_000)
    public void scanProcessTimeouts() {
        List<AfterSaleCaseEntity> candidates;
        try {
            candidates = caseMapper.selectProcessTimeoutCandidates(BATCH_LIMIT);
        } catch (Exception e) {
            log.error("CaseProcessTimeoutWorker.scan.error", "掃描過期案件失敗", e);
            return;
        }

        if (candidates.isEmpty()) {
            return;
        }

        TimeoutPolicy policy = properties.getCaseConfig().getTimeoutPolicy();
        log.info("CaseProcessTimeoutWorker.found",
                "發現 " + candidates.size() + " 筆賣家處理逾時案件, policy=" + policy);

        for (AfterSaleCaseEntity caseEntity : candidates) {
            try {
                handleOne(caseEntity, policy);
            } catch (PrincipalResolutionFailedException e) {
                log.error("CaseProcessTimeoutWorker.resolve_principals.failed",
                        "身分反解失敗，本輪跳過（未進 tx、未 CAS），下一 tick 重試, caseNo="
                                + caseEntity.getCaseNo() + ", policy=" + policy, e);
            } catch (Exception e) {
                log.error("CaseProcessTimeoutWorker.handle.error",
                        "代決單筆案件失敗, caseNo=" + caseEntity.getCaseNo() + ", policy=" + policy, e);
            }
        }
    }

    private void handleOne(AfterSaleCaseEntity caseEntity, TimeoutPolicy policy) {
        switch (policy) {
            case AUTO_REJECT -> autoRejectOne(caseEntity);
            case AUTO_ESCALATE -> escalateOne(caseEntity);
        }
    }

    private void autoRejectOne(AfterSaleCaseEntity caseEntity) {
        String caseNo = caseEntity.getCaseNo();
        LocalDateTime now = DateTimeUtils.nowUtc();
        int hours = properties.getCaseConfig().getProcessDeadlineHours();

        EventPrincipals principals =
                eventPublisher.resolveEventPrincipals(caseEntity.getStoreId(), caseEntity.getBuyerId());

        try {
            autoRejectService.autoReject(caseNo, now, hours,
                    caseEntity.getOrderNo(), caseEntity.getBuyerId(), caseEntity.getStoreId(),
                    principals);
        } catch (CaseAutoRejectService.OptimisticLockLostException e) {
            log.info("CaseProcessTimeoutWorker.skip",
                    "案件已被他人處理或狀態變更, affected=0", "caseNo", caseNo);
            return;
        }

        log.info("CaseProcessTimeoutWorker.auto_rejected",
                "案件已自動拒絕, processDeadlineHours=" + hours, "caseNo", caseNo);
    }

    private void escalateOne(AfterSaleCaseEntity caseEntity) {
        String caseNo = caseEntity.getCaseNo();
        LocalDateTime now = DateTimeUtils.nowUtc();

        EventPrincipals principals =
                eventPublisher.resolveEventPrincipals(caseEntity.getStoreId(), caseEntity.getBuyerId());

        boolean escalated = escalationService.escalate(caseNo, now,
                caseEntity.getOrderNo(), caseEntity.getBuyerId(), caseEntity.getStoreId(),
                principals);
        if (!escalated) {
            log.info("CaseProcessTimeoutWorker.skip",
                    "案件已被他人處理或狀態變更, affected=0", "caseNo", caseNo);
            return;
        }

        int hours = properties.getCaseConfig().getProcessDeadlineHours();

        log.info("CaseProcessTimeoutWorker.escalated",
                "案件已自動升級, processDeadlineHours=" + hours, "caseNo", caseNo);
    }
}
