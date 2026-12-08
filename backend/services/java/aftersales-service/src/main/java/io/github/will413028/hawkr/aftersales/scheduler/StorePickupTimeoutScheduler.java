package io.github.will413028.hawkr.aftersales.scheduler;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.service.EventPrincipals;
import io.github.will413028.hawkr.aftersales.service.PrincipalResolutionFailedException;
import io.github.will413028.hawkr.aftersales.service.ReturnReceiptService;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.List;

@Component
public class StorePickupTimeoutScheduler {
    private static final ObsLogger log = ObsLogger.forClass(StorePickupTimeoutScheduler.class);

    private static final int BATCH_LIMIT = 200;

    private final AfterSaleCaseMapper caseMapper;
    private final ReturnReceiptService returnReceiptService;
    private final AfterSalesProperties properties;

    public StorePickupTimeoutScheduler(AfterSaleCaseMapper caseMapper,
                                        ReturnReceiptService returnReceiptService,
                                        AfterSalesProperties properties) {
        this.caseMapper = caseMapper;
        this.returnReceiptService = returnReceiptService;
        this.properties = properties;
    }

    @Scheduled(cron = "${aftersales.return.store-pickup-scheduler-cron:0 */10 * * * ?}")
    public void checkStorePickupTimeout() {
        var cutoff = DateTimeUtils.nowUtc();
        List<String> expiredCaseNos = caseMapper.findStorePickupExpired(cutoff, BATCH_LIMIT);

        if (expiredCaseNos.isEmpty()) {
            return;
        }

        log.info("StorePickupTimeoutScheduler.found",
                "發現 " + expiredCaseNos.size() + " 筆 store_pickup 到期 case, cutoff=" + cutoff
                        + ", storePickupHours=" + properties.getReturnConfig().getStorePickupTimeoutHours());

        int succeeded = 0;
        int skipped = 0;
        int errors = 0;
        for (String caseNo : expiredCaseNos) {
            try {
                EventPrincipals principals = returnReceiptService.resolvePrincipalsForCaseStrict(caseNo);
                boolean ok = returnReceiptService.autoCompleteFromAtStore(caseNo, principals);
                if (ok) {
                    succeeded++;
                } else {
                    skipped++;
                }
            } catch (PrincipalResolutionFailedException e) {
                errors++;
                log.error("StorePickupTimeoutScheduler.resolve_principals.failed",
                        "身分反解失敗，本輪跳過（未進 tx、未 CAS），下一 tick 重試, caseNo=" + caseNo, e);
            } catch (Exception e) {
                errors++;
                log.error("StorePickupTimeoutScheduler.error",
                        "處理 store pickup 逾時異常, caseNo=" + caseNo, e);
            }
        }

        log.info("StorePickupTimeoutScheduler.done",
                "store pickup 批次完成, succeeded=" + succeeded
                        + ", skipped=" + skipped + ", errors=" + errors);
    }
}
