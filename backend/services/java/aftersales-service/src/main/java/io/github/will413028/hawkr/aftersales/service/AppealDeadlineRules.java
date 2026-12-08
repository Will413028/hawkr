package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;

import java.time.LocalDateTime;

public final class AppealDeadlineRules {
    private AppealDeadlineRules() {
    }

    public static LocalDateTime computeDeadline(AfterSaleCaseEntity caseEntity, int deadlineHours) {
        if (caseEntity == null) {
            return null;
        }
        String status = caseEntity.getStatus();
        if (AfterSaleCaseStatus.REJECTED.value().equals(status)) {
            return plusHoursOrNull(caseEntity.getLastRejectedAt(), deadlineHours);
        }
        if (AfterSaleCaseStatus.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT.value().equals(status)) {
            return plusHoursOrNull(caseEntity.getClosedAt(), deadlineHours);
        }
        return null;
    }

    private static LocalDateTime plusHoursOrNull(LocalDateTime base, int hours) {
        return base == null ? null : base.plusHours(hours);
    }
}
