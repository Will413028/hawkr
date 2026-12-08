package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.order.grpc.client.AfterSalesGrpcClient;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import org.springframework.stereotype.Service;

@Service
public class OrderCountdownService {
    private static final ObsLogger log = ObsLogger.forClass(OrderCountdownService.class);

    private final OrderRepository orderRepository;
    private final AfterSalesGrpcClient afterSalesGrpcClient;

    public OrderCountdownService(OrderRepository orderRepository,
                                 AfterSalesGrpcClient afterSalesGrpcClient) {
        this.orderRepository = orderRepository;
        this.afterSalesGrpcClient = afterSalesGrpcClient;
    }

    public void pause(String orderNo, String reason) {
        int affected = orderRepository.pauseCountdown(orderNo);
        if (affected > 0) {
            log.info("OrderCountdownService.pause.success",
                    "暫停自動完成倒數成功 reason=" + reason, "orderNo", orderNo);
        } else {
            log.info("OrderCountdownService.pause.skip",
                    "訂單非 status=40 或已暫停，跳過 reason=" + reason, "orderNo", orderNo);
        }
    }

    public void tryResume(String orderNo, String reason) {
        if (afterSalesGrpcClient.hasActiveCase(orderNo)) {
            log.info("OrderCountdownService.resume.skip.activeCase",
                    "訂單仍有活躍 case，不恢復倒數 reason=" + reason, "orderNo", orderNo);
            return;
        }
        int affected = orderRepository.resumeCountdown(orderNo);
        if (affected > 0) {
            log.info("OrderCountdownService.resume.success",
                    "恢復自動完成倒數成功 reason=" + reason, "orderNo", orderNo);
        } else {
            log.info("OrderCountdownService.resume.skip",
                    "訂單非 status=40 或未暫停，跳過 reason=" + reason, "orderNo", orderNo);
        }
    }
}
