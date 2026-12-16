package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.entity.AfterSaleAuditLogEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleAuditLogMapper;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAuditActor;
import com.fasterxml.jackson.databind.ObjectMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;

@Service
@RequiredArgsConstructor
public class AfterSaleAuditService {
    private static final ObsLogger log = ObsLogger.forClass(AfterSaleAuditService.class);

    private final AfterSaleAuditLogMapper auditLogMapper;
    private final ObjectMapper objectMapper;

    public void log(String caseNo, Long cancelId, Long actorId,
                    String actorType, String action, Object detail) {
        AfterSaleAuditLogEntity entity = new AfterSaleAuditLogEntity();
        entity.setCaseNo(caseNo);
        entity.setCancelId(cancelId);
        switch (AfterSaleAuditActor.fromValue(actorType)) {
            case ADMIN -> entity.setActorAdminAccountId(actorId);
            case BUYER -> entity.setActorBuyerId(actorId);
            case SELLER -> entity.setActorStoreId(actorId);
            case SYSTEM -> {  }
        }
        entity.setActorType(actorType);
        entity.setAction(action);

        if (detail != null) {
            try {
                entity.setDetail(objectMapper.writeValueAsString(detail));
            } catch (Exception e) {
                log.warn("AfterSaleAuditService.serializeDetail.failed",
                        "序列化稽核日誌 detail 失敗, action=" + action, "caseNo", caseNo != null ? caseNo : "");
                entity.setDetail(String.valueOf(detail));
            }
        }

        auditLogMapper.insert(entity);
    }
}
