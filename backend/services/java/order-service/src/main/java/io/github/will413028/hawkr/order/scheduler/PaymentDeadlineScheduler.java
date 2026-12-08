package io.github.will413028.hawkr.order.scheduler;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.OrderCancelReason;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.order.service.OrderExpiryCancellationService;
import org.springframework.scheduling.annotation.SchedulingConfigurer;
import org.springframework.scheduling.config.ScheduledTaskRegistrar;
import org.springframework.stereotype.Component;

import java.util.List;

@Component
public class PaymentDeadlineScheduler implements SchedulingConfigurer {
    private static final ObsLogger log = ObsLogger.forClass(PaymentDeadlineScheduler.class);

    private final OrderRepository orderRepository;
    private final OrderExpiryCancellationService orderExpiryCancellationService;
    private final OrderConfig orderConfig;

    public PaymentDeadlineScheduler(
            OrderRepository orderRepository,
            OrderExpiryCancellationService orderExpiryCancellationService,
            OrderConfig orderConfig
    ) {
        this.orderRepository = orderRepository;
        this.orderExpiryCancellationService = orderExpiryCancellationService;
        this.orderConfig = orderConfig;
    }

    @Override
    public void configureTasks(ScheduledTaskRegistrar taskRegistrar) {
        taskRegistrar.addFixedDelayTask(this::cancelExpiredOrders, orderConfig.getCancelScanIntervalMs());
    }

    public void cancelExpiredOrders() {
        List<OrderEntity> expiredOrders = orderRepository.findExpiredPendingOrders();

        if (expiredOrders.isEmpty()) {
            return;
        }

        log.info("PaymentDeadlineScheduler.scan.found",
                "發現超時待付款訂單",
                "count", String.valueOf(expiredOrders.size()));

        for (OrderEntity order : expiredOrders) {
            try {
                boolean cancelled = orderExpiryCancellationService.cancelPendingOrder(
                        order.getOrderNo(), OrderCancelReason.PAYMENT_TIMEOUT.value());
                if (cancelled) {
                    log.info("PaymentDeadlineScheduler.cancel.success",
                            "超時自動取消訂單",
                            "orderNo", order.getOrderNo());
                }
            } catch (Exception e) {
                log.error("PaymentDeadlineScheduler.cancel.error",
                        "取消超時訂單失敗: " + order.getOrderNo(), e);
            }
        }
    }
}
