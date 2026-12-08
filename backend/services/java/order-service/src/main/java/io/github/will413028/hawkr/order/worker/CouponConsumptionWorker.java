package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.CouponConsumptionTaskEntity;
import io.github.will413028.hawkr.order.checkout.client.CheckoutCouponGrpcClient;
import io.github.will413028.hawkr.order.checkout.client.CouponNoVoucherForOrderException;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.common.utils.code.OrderStatus;
import io.github.will413028.hawkr.order.repository.CouponConsumptionTaskRepository;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.List;

@Component
public class CouponConsumptionWorker {
    private static final ObsLogger log = ObsLogger.forClass(CouponConsumptionWorker.class);
    private static final int BATCH_SIZE = 20;

    static final long CLAIM_LEASE_SEC = 135L;

    private final CouponConsumptionTaskRepository couponConsumptionTaskRepository;
    private final CheckoutCouponGrpcClient checkoutCouponGrpcClient;
    private final OrderRepository orderRepository;

    public CouponConsumptionWorker(CouponConsumptionTaskRepository couponConsumptionTaskRepository,
                                   CheckoutCouponGrpcClient checkoutCouponGrpcClient,
                                   OrderRepository orderRepository) {
        this.couponConsumptionTaskRepository = couponConsumptionTaskRepository;
        this.checkoutCouponGrpcClient = checkoutCouponGrpcClient;
        this.orderRepository = orderRepository;
    }

    @Scheduled(fixedDelay = 45000, initialDelay = 20000)
    public void process() {
        List<CouponConsumptionTaskEntity> tasks = couponConsumptionTaskRepository.findRetryable(BATCH_SIZE);
        for (CouponConsumptionTaskEntity task : tasks) {
            processTask(task);
        }
    }

    private void processTask(CouponConsumptionTaskEntity task) {
        if (task.getRetryCount() >= task.getMaxRetryCount()) {
            couponConsumptionTaskRepository.markManualIntervention(task.getTaskId());
            log.info("CouponConsumptionWorker.manualIntervention", "超過最大重試次數，轉人工處理",
                    "taskId", String.valueOf(task.getTaskId()));
            return;
        }

        int claimed = couponConsumptionTaskRepository.claimTask(
                task.getTaskId(), DateTimeUtils.nowUtc().plusSeconds(CLAIM_LEASE_SEC));
        if (claimed == 0) {
            return;
        }

        log.info("CouponConsumptionWorker.process.start", "執行優惠券核銷",
                "taskId", String.valueOf(task.getTaskId()));

        try {
            runTask(task);

            couponConsumptionTaskRepository.markDone(task.getTaskId());
            log.info("CouponConsumptionWorker.process.done", "優惠券核銷成功",
                    "taskId", String.valueOf(task.getTaskId()));
        } catch (Exception e) {
            log.error("CouponConsumptionWorker.process.error", "優惠券核銷失敗，將重試", e);
            int retryDelay = calculateRetryDelay(task.getRetryCount());
            couponConsumptionTaskRepository.updateFailed(
                    task.getTaskId(),
                    OrderConstants.TASK_STATUS_FAILED,
                    e.getMessage(),
                    retryDelay
            );
        }
    }

    private void runTask(CouponConsumptionTaskEntity task) {
        String type = task.getTaskType();
        if (OrderConstants.COUPON_TASK_TYPE_CONSUME.equals(type)) {
            consume(task);
        } else if (OrderConstants.COUPON_TASK_TYPE_RELEASE.equals(type)) {
            checkoutCouponGrpcClient.releaseCouponByOrderNo(task.getOrderNo(), task.getCouponInstanceId());
        } else {
            throw new IllegalStateException("不認得的 coupon 任務型別：" + type);
        }
    }

    private void consume(CouponConsumptionTaskEntity task) {
        try {
            checkoutCouponGrpcClient.consumeCoupon(task.getCouponInstanceId(), task.getBuyerId(), task.getOrderNo());
        } catch (CouponNoVoucherForOrderException e) {
            OrderEntity order = orderRepository.findByOrderNo(task.getOrderNo());
            if (order == null || !OrderStatus.CANCELLED.value().equals(order.getStatus())) {
                throw e;
            }
            log.info("CouponConsumptionWorker.consume.orderCancelled", "訂單已取消且券已釋放，核銷任務視為完成",
                    "orderNo", task.getOrderNo());
        }
    }

    private int calculateRetryDelay(int retryCount) {
        return Math.min(60 * (1 << Math.min(retryCount, 6)), 3600);
    }
}
