package io.github.will413028.hawkr.aftersales.scheduler;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.service.AfterSalesEventPublisher;
import io.github.will413028.hawkr.aftersales.service.EventPrincipals;
import io.github.will413028.hawkr.aftersales.service.PrincipalResolutionFailedException;
import io.github.will413028.hawkr.aftersales.service.ReturnPendingTimeoutCloseService;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.LocalDateTime;
import java.util.List;

@Component
public class ReturnTimeoutWorker {
    private static final ObsLogger log = ObsLogger.forClass(ReturnTimeoutWorker.class);

    private final AfterSaleCaseMapper caseMapper;
    private final ReturnPendingTimeoutCloseService closeService;
    private final AfterSalesEventPublisher eventPublisher;

    public ReturnTimeoutWorker(AfterSaleCaseMapper caseMapper,
                                ReturnPendingTimeoutCloseService closeService,
                                AfterSalesEventPublisher eventPublisher) {
        this.caseMapper = caseMapper;
        this.closeService = closeService;
        this.eventPublisher = eventPublisher;
    }

    @Scheduled(cron = "${aftersales.return.timeout-scheduler-cron:0 */10 * * * ?}")
    public void checkReturnTimeout() {
        LocalDateTime now = DateTimeUtils.nowUtc();

        List<AfterSaleCaseEntity> expired = caseMapper.selectList(
                new LambdaQueryWrapper<AfterSaleCaseEntity>()
                        .eq(AfterSaleCaseEntity::getStatus, AfterSaleCaseStatus.RETURN_PENDING.value())
                        .isNotNull(AfterSaleCaseEntity::getShipBackDeadlineAt)
                        .le(AfterSaleCaseEntity::getShipBackDeadlineAt, now)
        );

        if (expired.isEmpty()) {
            return;
        }

        log.info("ReturnTimeoutWorker.found", "發現 " + expired.size() + " 筆待寄回逾時案件");

        for (AfterSaleCaseEntity entity : expired) {
            try {
                EventPrincipals principals =
                        eventPublisher.resolveEventPrincipals(entity.getStoreId(), entity.getBuyerId());
                closeService.closeExpiredCase(entity, now, principals);
            } catch (PrincipalResolutionFailedException e) {
                log.error("ReturnTimeoutWorker.resolve_principals.failed",
                        "身分反解失敗，本輪跳過（未進 tx、未 CAS），下一 tick 重試, caseNo="
                                + entity.getCaseNo(), e);
            } catch (Exception e) {
                log.error("ReturnTimeoutWorker.error",
                        "處理待寄回逾時案件異常, caseNo=" + entity.getCaseNo(), e);
            }
        }
    }
}
