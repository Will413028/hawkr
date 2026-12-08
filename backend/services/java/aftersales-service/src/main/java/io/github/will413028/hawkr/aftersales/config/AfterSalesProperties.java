package io.github.will413028.hawkr.aftersales.config;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;

@Data
@ConfigurationProperties("aftersales")
public class AfterSalesProperties {
    private CaseConfig caseConfig = new CaseConfig();

    private ReturnConfig returnConfig = new ReturnConfig();

    private RefundConfig refund = new RefundConfig();

    private AppealConfig appeal = new AppealConfig();

    @Data
    public static class CaseConfig {
        private int applyDeadlineHours = 60;
        private int processDeadlineHours = 72;
        private TimeoutPolicy timeoutPolicy = TimeoutPolicy.AUTO_REJECT;
        private int maxEvidenceCount = 3;
    }

    public enum TimeoutPolicy {
        AUTO_REJECT,
        AUTO_ESCALATE
    }

    @Data
    public static class ReturnConfig {
        private int timeoutDays = 7;
        private String timeoutSchedulerCron = "0 */10 * * * ?";
        private int autoConfirmReceiptHours = 48;
        private String autoConfirmSchedulerCron = "0 */10 * * * ?";
        private int storePickupTimeoutHours = 72;
        private String storePickupSchedulerCron = "0 */10 * * * ?";
        private String warnSchedulerCron = "0 */5 * * * ?";
    }

    @Data
    public static class RefundConfig {
        private long workerIntervalMs = 10000;
        private int maxRetryCount = 10;
    }

    @Data
    public static class AppealConfig {
        private int deadlineHours = 72;
        private int payoutHoldGraceMinutes = 15;
        private int maxEvidenceCount = 5;
        private int defaultPageSize = 20;
        private int maxPageSize = 100;
    }
}
