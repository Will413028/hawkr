package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.FinancialLogType;
import io.github.will413028.hawkr.common.utils.code.RefundSource;
import io.github.will413028.hawkr.order.entity.AutoRefundTaskEntity;
import io.github.will413028.hawkr.order.repository.AutoRefundTaskRepository;
import io.github.will413028.hawkr.order.mq.OrderRefundFinalizedOutboxWriter;
import io.github.will413028.hawkr.order.repository.FinancialLogRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class AutoRefundTxHandler {
    private final AutoRefundTaskRepository autoRefundTaskRepository;
    private final FinancialLogRepository financialLogRepository;
    private final OrderRefundFinalizedOutboxWriter refundFinalizedOutboxWriter;

    public AutoRefundTxHandler(AutoRefundTaskRepository autoRefundTaskRepository,
                               FinancialLogRepository financialLogRepository,
                               OrderRefundFinalizedOutboxWriter refundFinalizedOutboxWriter) {
        this.autoRefundTaskRepository = autoRefundTaskRepository;
        this.financialLogRepository = financialLogRepository;
        this.refundFinalizedOutboxWriter = refundFinalizedOutboxWriter;
    }

    @Transactional
    public void completeAutoRefund(AutoRefundTaskEntity task, String externalRefId) {
        autoRefundTaskRepository.markDone(task.getTaskId());

        financialLogRepository.insertIdempotent(
                TsidUtil.generate(),
                task.getOrderNo(),
                FinancialLogType.REFUND_ORIGINAL.value(),
                task.getAmount(),
                externalRefId
        );

        refundFinalizedOutboxWriter.write(task.getOrderNo(), RefundSource.AUTO_REFUND,
                externalRefId, task.getAmount(), null, null, null);
    }
}
