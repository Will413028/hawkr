package io.github.will413028.hawkr.aftersales.scheduler;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.service.AfterSalesEventPublisher;
import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.LocalDateTime;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

@Component
public class ReturnTwentyFourHourWarnScheduler {
    private static final ObsLogger log = ObsLogger.forClass(ReturnTwentyFourHourWarnScheduler.class);

    private static final int BATCH_LIMIT = 200;
    private static final long WARN_AHEAD_HOURS = 24;

    private final AfterSaleCaseMapper caseMapper;
    private final AfterSalesEventPublisher eventPublisher;

    public ReturnTwentyFourHourWarnScheduler(AfterSaleCaseMapper caseMapper,
                                              AfterSalesEventPublisher eventPublisher) {
        this.caseMapper = caseMapper;
        this.eventPublisher = eventPublisher;
    }

    @Scheduled(cron = "${aftersales.return.warn-scheduler-cron:0 */5 * * * ?}")
    public void checkWarnings() {
        LocalDateTime now = DateTimeUtils.nowUtc();
        LocalDateTime cutoff = now.plusHours(WARN_AHEAD_HOURS);

        scanStorePickupWarn(now, cutoff);
        scanConfirmReceiptWarn(now, cutoff);
        scanShipBackWarn(now, cutoff);
    }

    private void scanStorePickupWarn(LocalDateTime now, LocalDateTime cutoff) {
        List<String> candidates = caseMapper.findStorePickup24hWarnCandidates(now, cutoff, BATCH_LIMIT);
        if (candidates.isEmpty()) return;

        log.info("ReturnTwentyFourHourWarnScheduler.storeWarn.found",
                "發現 " + candidates.size() + " 筆 超商待取剩 24h 預警候選");

        int sent = 0;
        for (String caseNo : candidates) {
            try {
                AfterSaleCaseEntity caseEntity = caseMapper.selectOne(
                        new LambdaQueryWrapper<AfterSaleCaseEntity>()
                                .eq(AfterSaleCaseEntity::getCaseNo, caseNo));
                if (caseEntity == null) {
                    continue;
                }
                Map<String, Object> extra = new HashMap<>();
                extra.put("shipping_method", caseEntity.getReturnShippingMethod());
                extra.put("deadline_at",
                        caseEntity.getStorePickupDeadlineAt() != null
                                ? caseEntity.getStorePickupDeadlineAt().toString() : null);
                boolean published = eventPublisher.tryPublishCaseTransitionWithContext(
                        AfterSalesEventType.CASE_RETURN_AT_STORE_24H.value(),
                        MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_AT_STORE_24H,
                        caseNo, caseEntity.getOrderNo(),
                        caseEntity.getBuyerId(), caseEntity.getStoreId(),
                        "system", extra);
                if (!published) {
                    log.warn("ReturnTwentyFourHourWarnScheduler.storeWarn.publishFailed",
                            "publish 失敗，不 stamp，下一輪重發, caseNo=" + caseNo);
                    continue;
                }
                caseMapper.stampStorePickup24hWarned(caseNo, DateTimeUtils.nowUtc());
                sent++;
            } catch (Exception e) {
                log.error("ReturnTwentyFourHourWarnScheduler.storeWarn.error",
                        "處理超商待取 24h 預警異常, caseNo=" + caseNo, e);
            }
        }

        log.info("ReturnTwentyFourHourWarnScheduler.storeWarn.done", "送出 FCM 數=" + sent);
    }

    private void scanConfirmReceiptWarn(LocalDateTime now, LocalDateTime cutoff) {
        List<String> candidates = caseMapper.findConfirmReceipt24hWarnCandidates(now, cutoff, BATCH_LIMIT);
        if (candidates.isEmpty()) return;

        log.info("ReturnTwentyFourHourWarnScheduler.confirmWarn.found",
                "發現 " + candidates.size() + " 筆 確認收貨剩 24h 預警候選");

        int sent = 0;
        for (String caseNo : candidates) {
            try {
                AfterSaleCaseEntity caseEntity = caseMapper.selectOne(
                        new LambdaQueryWrapper<AfterSaleCaseEntity>()
                                .eq(AfterSaleCaseEntity::getCaseNo, caseNo));
                if (caseEntity == null) {
                    continue;
                }
                Map<String, Object> extra = new HashMap<>();
                extra.put("shipping_method", caseEntity.getReturnShippingMethod());
                extra.put("deadline_at",
                        caseEntity.getAutoConfirmAt() != null
                                ? caseEntity.getAutoConfirmAt().toString() : null);
                boolean published = eventPublisher.tryPublishCaseTransitionWithContext(
                        AfterSalesEventType.CASE_RETURN_DELIVERED_24H.value(),
                        MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_DELIVERED_24H,
                        caseNo, caseEntity.getOrderNo(),
                        caseEntity.getBuyerId(), caseEntity.getStoreId(),
                        "system", extra);
                if (!published) {
                    log.warn("ReturnTwentyFourHourWarnScheduler.confirmWarn.publishFailed",
                            "publish 失敗，不 stamp，下一輪重發, caseNo=" + caseNo);
                    continue;
                }
                caseMapper.stampConfirmReceipt24hWarned(caseNo, DateTimeUtils.nowUtc());
                sent++;
            } catch (Exception e) {
                log.error("ReturnTwentyFourHourWarnScheduler.confirmWarn.error",
                        "處理確認收貨 24h 預警異常, caseNo=" + caseNo, e);
            }
        }

        log.info("ReturnTwentyFourHourWarnScheduler.confirmWarn.done", "送出 FCM 數=" + sent);
    }

    private void scanShipBackWarn(LocalDateTime now, LocalDateTime cutoff) {
        List<String> candidates = caseMapper.findShipBack24hWarnCandidates(now, cutoff, BATCH_LIMIT);
        if (candidates.isEmpty()) return;

        log.info("ReturnTwentyFourHourWarnScheduler.shipBackWarn.found",
                "發現 " + candidates.size() + " 筆 待寄回剩 24h 預警候選");

        int sent = 0;
        for (String caseNo : candidates) {
            try {
                AfterSaleCaseEntity caseEntity = caseMapper.selectOne(
                        new LambdaQueryWrapper<AfterSaleCaseEntity>()
                                .eq(AfterSaleCaseEntity::getCaseNo, caseNo));
                if (caseEntity == null) {
                    continue;
                }
                Map<String, Object> extra = new HashMap<>();
                extra.put("shipping_method", caseEntity.getReturnShippingMethod());
                extra.put("deadline_at",
                        caseEntity.getShipBackDeadlineAt() != null
                                ? caseEntity.getShipBackDeadlineAt().toString() : null);
                boolean published = eventPublisher.tryPublishCaseTransitionWithContext(
                        AfterSalesEventType.CASE_RETURN_PENDING_24H.value(),
                        MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_PENDING_24H,
                        caseNo, caseEntity.getOrderNo(),
                        caseEntity.getBuyerId(), caseEntity.getStoreId(),
                        "system", extra);
                if (!published) {
                    log.warn("ReturnTwentyFourHourWarnScheduler.shipBackWarn.publishFailed",
                            "publish 失敗，不 stamp，下一輪重發, caseNo=" + caseNo);
                    continue;
                }
                caseMapper.stampShipBack24hWarned(caseNo, DateTimeUtils.nowUtc());
                sent++;
            } catch (Exception e) {
                log.error("ReturnTwentyFourHourWarnScheduler.shipBackWarn.error",
                        "處理待寄回 24h 預警異常, caseNo=" + caseNo, e);
            }
        }

        log.info("ReturnTwentyFourHourWarnScheduler.shipBackWarn.done", "送出 FCM 數=" + sent);
    }
}
