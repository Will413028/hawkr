package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleAppealEventEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleAppealEventMapper;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAppealEventType;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;

@Service
public class CaseEscalationService {
    private final AfterSaleCaseMapper caseMapper;
    private final AfterSaleAppealEventMapper appealEventMapper;
    private final AfterSalesProperties properties;
    private final AfterSalesEventPublisher eventPublisher;

    public CaseEscalationService(AfterSaleCaseMapper caseMapper,
                                  AfterSaleAppealEventMapper appealEventMapper,
                                  AfterSalesProperties properties,
                                  AfterSalesEventPublisher eventPublisher) {
        this.caseMapper = caseMapper;
        this.appealEventMapper = appealEventMapper;
        this.properties = properties;
        this.eventPublisher = eventPublisher;
    }

    @Transactional
    public boolean escalate(String caseNo, LocalDateTime now,
                            String orderNo, Long buyerId, Long storeId,
                            EventPrincipals principals) {
        int affected = caseMapper.markAutoEscalated(caseNo, now);
        if (affected != 1) {
            return false;
        }

        AfterSaleAppealEventEntity event = new AfterSaleAppealEventEntity();
        event.setCaseNo(caseNo);
        event.setEventType(AfterSaleAppealEventType.AUTO_ESCALATED.value());
        event.setActorType("SYSTEM");
        event.setActorId(null);
        event.setLabel("系統自動升級");
        int hours = properties.getCaseConfig().getProcessDeadlineHours();
        event.setDescription("賣家未在 " + hours + " 小時內處理，案件自動升級至平台仲裁");
        appealEventMapper.insert(event);

        boolean published = eventPublisher.tryPublishCaseAutoEscalated(
                caseNo, orderNo, buyerId, storeId, hours, principals);
        if (!published) {
            throw new EventPublishFailedException(
                    AfterSalesEventType.CASE_AUTO_ESCALATED.value(), caseNo);
        }

        return true;
    }
}
