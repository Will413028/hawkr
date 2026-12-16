package io.github.will413028.hawkr.common.utils.code.helper;

import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAppealState;

public final class AfterSaleCaseStatusRules {
    private AfterSaleCaseStatusRules() {
    }

    public static boolean isActive(AfterSaleCaseStatus status, String appealState) {
        if (status == null) {
            return false;
        }
        boolean terminalOrRejected = status == AfterSaleCaseStatus.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT
                || status == AfterSaleCaseStatus.CLOSED
                || status == AfterSaleCaseStatus.REJECTED
                || status == AfterSaleCaseStatus.CANCELLED
                || status == AfterSaleCaseStatus.CANCELLED_BY_CONFIRM_RECEIPT;
        if (!terminalOrRejected) {
            return true;
        }
        boolean appealed = isAppealed(appealState);
        if (appealed && (status == AfterSaleCaseStatus.REJECTED
                || status == AfterSaleCaseStatus.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT)) {
            return true;
        }
        return false;
    }

    public static PayoutBlock payoutBlock(AfterSaleCaseStatus status, String appealState) {
        if (status == null) {
            return PayoutBlock.INDEFINITE;
        }
        if (status == AfterSaleCaseStatus.CLOSED
                || status == AfterSaleCaseStatus.CANCELLED
                || status == AfterSaleCaseStatus.CANCELLED_BY_CONFIRM_RECEIPT) {
            return PayoutBlock.NONE;
        }
        if ((status == AfterSaleCaseStatus.REJECTED
                || status == AfterSaleCaseStatus.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT)
                && AfterSaleAppealState.NONE.value().equals(nvlAppealState(appealState))) {
            return PayoutBlock.UNTIL_APPEAL_DEADLINE;
        }
        return PayoutBlock.INDEFINITE;
    }

    public enum PayoutBlock {
        NONE,
        UNTIL_APPEAL_DEADLINE,
        INDEFINITE
    }

    private static String nvlAppealState(String appealState) {
        return appealState == null ? AfterSaleAppealState.NONE.value() : appealState;
    }

    public static boolean isTerminalOverrideToCompleted(AfterSaleCaseStatus status, String appealState) {
        if (status == null) {
            return false;
        }
        if (status == AfterSaleCaseStatus.CLOSED) {
            return true;
        }
        if (status == AfterSaleCaseStatus.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT) {
            return !isAppealed(appealState);
        }
        return false;
    }

    public static boolean overridesOrderLifecycle(AfterSaleCaseStatus status) {
        return status != null
                && status != AfterSaleCaseStatus.REJECTED
                && status != AfterSaleCaseStatus.CANCELLED
                && status != AfterSaleCaseStatus.CANCELLED_BY_CONFIRM_RECEIPT;
    }

    private static boolean isAppealed(String appealState) {
        return AfterSaleAppealState.APPEALED.value().equals(appealState);
    }
}
