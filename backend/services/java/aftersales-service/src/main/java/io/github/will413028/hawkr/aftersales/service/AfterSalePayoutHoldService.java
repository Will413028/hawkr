package io.github.will413028.hawkr.aftersales.service;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;
import io.github.will413028.hawkr.common.utils.code.helper.AfterSaleCaseStatusRules;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;

import java.time.LocalDateTime;
import java.util.List;

@Service
@RequiredArgsConstructor
public class AfterSalePayoutHoldService {
    private static final ObsLogger log = ObsLogger.forClass(AfterSalePayoutHoldService.class);

    private final AfterSaleCaseMapper caseMapper;
    private final AfterSalesProperties properties;

    public enum HoldReason {
        NONE,
        ACTIVE_CASE,
        APPEAL_WINDOW_OPEN,
        APPEAL_IN_FLIGHT
    }

    public record PayoutHold(boolean hold, LocalDateTime holdUntil, HoldReason reason, String caseNo) {
        static PayoutHold released() {
            return new PayoutHold(false, null, HoldReason.NONE, null);
        }
    }

    public PayoutHold getPayoutHold(String orderNo) {
        List<AfterSaleCaseEntity> cases = caseMapper.selectList(
                new LambdaQueryWrapper<AfterSaleCaseEntity>().eq(AfterSaleCaseEntity::getOrderNo, orderNo));
        if (cases == null || cases.isEmpty()) {
            return PayoutHold.released();
        }

        int deadlineHours = properties.getAppeal().getDeadlineHours();
        int graceMinutes = properties.getAppeal().getPayoutHoldGraceMinutes();
        LocalDateTime now = DateTimeUtils.nowUtc();

        LocalDateTime latestBoundedUntil = null;
        String latestBoundedCaseNo = null;

        for (AfterSaleCaseEntity c : cases) {
            AfterSaleCaseStatus status = AfterSaleCaseStatus.isValidValue(c.getStatus())
                    ? AfterSaleCaseStatus.fromValue(c.getStatus())
                    : null;

            switch (AfterSaleCaseStatusRules.payoutBlock(status, c.getAppealState())) {
                case NONE -> {
                }
                case INDEFINITE -> {
                    log.info("AfterSalePayoutHoldService.hold.indefinite",
                            "撥款 hold（無時間界）status=" + c.getStatus()
                                    + ", appealState=" + c.getAppealState()
                                    + ", orderNo=" + orderNo,
                            "caseNo", c.getCaseNo());
                    return new PayoutHold(true, null, HoldReason.ACTIVE_CASE, c.getCaseNo());
                }
                case UNTIL_APPEAL_DEADLINE -> {
                    LocalDateTime deadline = AppealDeadlineRules.computeDeadline(c, deadlineHours);
                    if (deadline == null) {
                        continue;
                    }
                    LocalDateTime until = deadline.plusMinutes(graceMinutes);
                    if (!now.isBefore(until)) {
                        if (!confirmStillReleasableUnderLock(c, orderNo, deadlineHours, graceMinutes)) {
                            return new PayoutHold(true, null, HoldReason.APPEAL_IN_FLIGHT, c.getCaseNo());
                        }
                        continue;
                    }
                    if (latestBoundedUntil == null || until.isAfter(latestBoundedUntil)) {
                        latestBoundedUntil = until;
                        latestBoundedCaseNo = c.getCaseNo();
                    }
                }
            }
        }

        if (latestBoundedUntil == null) {
            return PayoutHold.released();
        }
        log.info("AfterSalePayoutHoldService.hold.appealWindow",
                "撥款 hold（申訴窗未關）holdUntil=" + latestBoundedUntil + ", orderNo=" + orderNo,
                "caseNo", latestBoundedCaseNo);
        return new PayoutHold(true, latestBoundedUntil, HoldReason.APPEAL_WINDOW_OPEN, latestBoundedCaseNo);
    }

    private boolean confirmStillReleasableUnderLock(AfterSaleCaseEntity candidate, String orderNo,
                                                   int deadlineHours, int graceMinutes) {
        AfterSaleCaseEntity fresh = caseMapper.tryLockCaseForPayoutRelease(candidate.getCaseNo());
        if (fresh == null) {
            log.warn("AfterSalePayoutHoldService.hold.appealInFlight",
                    "申訴窗看似已過但該 case 正被持鎖（可能有在途申訴），fail-closed 不放行，"
                            + "orderNo=" + orderNo,
                    "caseNo", candidate.getCaseNo());
            return false;
        }

        AfterSaleCaseStatus freshStatus = AfterSaleCaseStatus.isValidValue(fresh.getStatus())
                ? AfterSaleCaseStatus.fromValue(fresh.getStatus())
                : null;
        boolean releasable = switch (AfterSaleCaseStatusRules.payoutBlock(
                freshStatus, fresh.getAppealState())) {
            case NONE -> true;
            case INDEFINITE -> false;
            case UNTIL_APPEAL_DEADLINE -> {
                LocalDateTime freshDeadline = AppealDeadlineRules.computeDeadline(fresh, deadlineHours);
                yield freshDeadline == null
                        || !DateTimeUtils.nowUtc().isBefore(freshDeadline.plusMinutes(graceMinutes));
            }
        };

        if (!releasable) {
            log.warn("AfterSalePayoutHoldService.hold.staleSnapshot",
                    "放行前持鎖重讀發現該 case 已變更（快照 appealState=" + candidate.getAppealState()
                            + "/status=" + candidate.getStatus()
                            + " → 實際 appealState=" + fresh.getAppealState()
                            + "/status=" + fresh.getStatus() + "），fail-closed 不放行，"
                            + "orderNo=" + orderNo,
                    "caseNo", candidate.getCaseNo());
        }
        return releasable;
    }
}
