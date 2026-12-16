package io.github.will413028.hawkr.order.config;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.stereotype.Component;

@Data
@Component
@ConfigurationProperties(prefix = "hawkr.order")
public class OrderConfig {
    private long paymentDeadlineSeconds = 86400;

    private long rfqPaymentDeadlineSeconds = 43200;

    private long payoutHoldRecheckSeconds = 600;

    private long cancelScanIntervalMs = 15000;

    private long outboxPublishIntervalMs = 5000;
}
