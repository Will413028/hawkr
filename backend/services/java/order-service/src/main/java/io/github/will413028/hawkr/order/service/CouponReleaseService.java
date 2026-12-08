package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.order.checkout.client.CheckoutCouponGrpcClient;
import io.github.will413028.hawkr.order.repository.CouponConsumptionTaskRepository;
import org.springframework.stereotype.Service;

@Service
public class CouponReleaseService {
    private static final ObsLogger log = ObsLogger.forClass(CouponReleaseService.class);

    public static final int LATE_LOCK_RECHECK_DELAY_SEC =
            (int) CheckoutCouponGrpcClient.INTERNAL_READ_DEADLINE_SEC + 20;

    private final CouponConsumptionTaskRepository taskRepository;
    private final CheckoutCouponGrpcClient couponClient;

    public CouponReleaseService(CouponConsumptionTaskRepository taskRepository,
                                CheckoutCouponGrpcClient couponClient) {
        this.taskRepository = taskRepository;
        this.couponClient = couponClient;
    }

    public void enqueueInTx(String orderNo, String couponInstanceId) {
        taskRepository.enqueueRelease(TsidUtil.generate(), orderNo, couponInstanceId);
    }

    public void release(String orderNo, String couponInstanceId) {
        try {
            couponClient.releaseCouponByOrderNo(orderNo, couponInstanceId);
        } catch (Exception e) {
            log.warn("CouponReleaseService.release.deferred", "當場釋券失敗，交由任務重試，orderNo=" + orderNo);
            return;
        }
        markDone(orderNo);
    }

    public void releaseWithLateLockRecheck(String orderNo) {
        try {
            taskRepository.enqueueReleaseAfter(TsidUtil.generate(), orderNo, null, LATE_LOCK_RECHECK_DELAY_SEC);
        } catch (Exception e) {
            log.error("CouponReleaseService.enqueueDelayed.error", "寫入延後釋券任務失敗，仍嘗試當場釋放", e);
        }
        try {
            couponClient.releaseCouponByOrderNo(orderNo, null);
        } catch (Exception e) {
            log.warn("CouponReleaseService.release.deferred", "當場釋券失敗，交由任務重試，orderNo=" + orderNo);
        }
    }

    private void markDone(String orderNo) {
        try {
            taskRepository.markReleaseDone(orderNo);
        } catch (Exception e) {
            log.warn("CouponReleaseService.markDone.error", "釋券已完成但任務標記失敗，worker 會重送（冪等），orderNo=" + orderNo);
        }
    }
}
