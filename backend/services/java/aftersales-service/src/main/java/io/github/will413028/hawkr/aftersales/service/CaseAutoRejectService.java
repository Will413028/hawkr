package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.entity.AfterSaleResolutionEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleResolutionMapper;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditAction;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditActor;
import io.github.will413028.hawkr.common.utils.code.AfterSaleRejectReason;
import io.github.will413028.hawkr.common.utils.code.AfterSaleResolutionType;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.Map;

@Service
public class CaseAutoRejectService {
    private final AfterSaleCaseMapper caseMapper;
    private final AfterSaleResolutionMapper resolutionMapper;
    private final AfterSaleAuditService auditService;
    private final AfterSalesEventPublisher eventPublisher;

    public CaseAutoRejectService(AfterSaleCaseMapper caseMapper,
                                  AfterSaleResolutionMapper resolutionMapper,
                                  AfterSaleAuditService auditService,
                                  AfterSalesEventPublisher eventPublisher) {
        this.caseMapper = caseMapper;
        this.resolutionMapper = resolutionMapper;
        this.auditService = auditService;
        this.eventPublisher = eventPublisher;
    }

    @Transactional
    public boolean autoReject(String caseNo, LocalDateTime now, int hours,
                              String orderNo, Long buyerId, Long storeId,
                              EventPrincipals principals) {
        AfterSaleResolutionEntity resolution = new AfterSaleResolutionEntity();
        resolution.setId(TsidUtil.generate());
        resolution.setCaseNo(caseNo);
        resolution.setResolutionType(AfterSaleResolutionType.REJECT.value());
        resolution.setRejectReason(AfterSaleRejectReason.SELLER_NO_RESPONSE.value());
        resolution.setRejectMessage("賣家未在 " + hours + " 小時內回應，系統代為拒絕");
        resolution.setResolvedBy(null);
        resolutionMapper.insert(resolution);

        int affected = caseMapper.markAutoRejected(caseNo, now);
        if (affected != 1) {
            throw new OptimisticLockLostException(caseNo);
        }

        auditService.log(caseNo, null, null,
                AfterSaleAuditActor.SYSTEM.value(),
                AfterSaleAuditAction.RESOLVE_REJECT.value(),
                Map.of("rejectReason", AfterSaleRejectReason.SELLER_NO_RESPONSE.value(),
                        "trigger", "PROCESS_TIMEOUT"));

        boolean published = eventPublisher.tryPublishCaseAutoRejected(
                caseNo, orderNo, buyerId, storeId, hours, principals);
        if (!published) {
            throw new EventPublishFailedException(
                    AfterSalesEventType.CASE_AUTO_REJECTED.value(), caseNo);
        }

        return true;
    }

    public static class OptimisticLockLostException extends RuntimeException {
        public OptimisticLockLostException(String caseNo) {
            super("AUTO_REJECT optimistic lock lost: " + caseNo);
        }
    }
}
