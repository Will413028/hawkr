package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.FinancialLogType;
import io.github.will413028.hawkr.common.utils.code.RefundSource;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.repository.FinancialLogRepository;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class SellerCancelRefundTxHandler {
    private static final ObsLogger log = ObsLogger.forClass(SellerCancelRefundTxHandler.class);

    private final OrderRepository orderRepository;
    private final FinancialLogRepository financialLogRepository;
    private final OrderRefundFinalizedOutboxWriter refundFinalizedOutboxWriter;

    public SellerCancelRefundTxHandler(OrderRepository orderRepository,
                                       FinancialLogRepository financialLogRepository,
                                       OrderRefundFinalizedOutboxWriter refundFinalizedOutboxWriter) {
        this.orderRepository = orderRepository;
        this.financialLogRepository = financialLogRepository;
        this.refundFinalizedOutboxWriter = refundFinalizedOutboxWriter;
    }

    @Transactional
    public void handleCancelCompleted(String orderNo, String cancelId) {
        if (cancelId == null || cancelId.isBlank()) {
            throw new IllegalStateException(
                    "cancel.completed payload 缺少 cancel_id，無法組成 refund_ref, orderNo=" + orderNo);
        }

        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            throw new IllegalStateException("cancel.completed 找不到訂單, orderNo=" + orderNo);
        }
        long refundAmount = order.getTotalActualAmount() == null ? 0L : order.getTotalActualAmount();
        String refundRef = "AS_CANCEL_" + cancelId;

        int logRows = financialLogRepository.insertIdempotent(
                TsidUtil.generate(),
                orderNo,
                FinancialLogType.REFUND_ORIGINAL.value(),
                refundAmount,
                refundRef);
        if (logRows == 0) {
            log.info("SellerCancelRefundTxHandler.duplicate",
                    "取消出貨退款流水已存在（重複投遞），冪等 skip 累加, refundRef=" + refundRef,
                    "orderNo", orderNo);
        }

        refundFinalizedOutboxWriter.write(orderNo, RefundSource.SELLER_CANCEL, refundRef,
                refundAmount, null, null, cancelId);
    }
}
