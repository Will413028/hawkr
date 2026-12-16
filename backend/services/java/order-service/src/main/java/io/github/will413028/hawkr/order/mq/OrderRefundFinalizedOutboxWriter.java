package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.context.ObsContext;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.FinancialLogType;
import io.github.will413028.hawkr.common.utils.code.OrderEventType;
import io.github.will413028.hawkr.common.utils.code.OutboxEventStatus;
import io.github.will413028.hawkr.common.utils.code.RefundSource;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.entity.OrderOutboxEntity;
import io.github.will413028.hawkr.order.mq.dto.OrderRefundFinalizedPayload;
import io.github.will413028.hawkr.order.repository.FinancialLogRepository;
import io.github.will413028.hawkr.order.repository.OrderOutboxMapper;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.stereotype.Component;

@Component
public class OrderRefundFinalizedOutboxWriter {
    private static final ObsLogger log = ObsLogger.forClass(OrderRefundFinalizedOutboxWriter.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    static final int REFUND_REF_MAX_LEN = 128;

    private final OrderRepository orderRepository;
    private final FinancialLogRepository financialLogRepository;
    private final OrderOutboxMapper orderOutboxMapper;
    private final ObsContext obsContext;

    public OrderRefundFinalizedOutboxWriter(OrderRepository orderRepository,
                                            FinancialLogRepository financialLogRepository,
                                            OrderOutboxMapper orderOutboxMapper,
                                            ObsContext obsContext) {
        this.orderRepository = orderRepository;
        this.financialLogRepository = financialLogRepository;
        this.orderOutboxMapper = orderOutboxMapper;
        this.obsContext = obsContext;
    }

    public void write(String orderNo,
                      RefundSource refundSource,
                      String refundRef,
                      long refundAmount,
                      String refundOutcome,
                      String caseNo,
                      String cancelId) {
        if (refundRef == null || refundRef.isBlank()) {
            throw new IllegalStateException(
                    "order.refund.finalized 的 refund_ref 為空, orderNo=" + orderNo
                            + ", refundSource=" + refundSource);
        }
        if (refundRef.length() > REFUND_REF_MAX_LEN) {
            throw new IllegalStateException(
                    "order.refund.finalized 的 refund_ref 超過 " + REFUND_REF_MAX_LEN
                            + " 字元（financial_logs.external_txn_id 上界）, orderNo=" + orderNo
                            + ", len=" + refundRef.length());
        }

        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            throw new IllegalStateException(
                    "order.refund.finalized 找不到訂單, orderNo=" + orderNo
                            + ", refundRef=" + refundRef);
        }

        long cumulative = financialLogRepository.sumAmountByType(
                orderNo, FinancialLogType.REFUND_ORIGINAL.value());

        String nowIso = DateTimeUtils.formatIso8601(DateTimeUtils.nowUtc());
        OrderRefundFinalizedPayload payload = new OrderRefundFinalizedPayload(
                orderNo, nowIso,
                str(order.getStoreId()), str(order.getBuyerId()),
                refundRef, refundSource.value(), blankToNull(refundOutcome),
                String.valueOf(refundAmount),
                str(order.getTotalActualAmount()),
                String.valueOf(cumulative),
                blankToNull(caseNo), blankToNull(cancelId),
                order.getPaymentMethod(), nowIso,
                obsContext.getCorrelationIdOrNull());

        OrderOutboxEntity outbox = new OrderOutboxEntity();
        outbox.setAggregateId(orderNo);
        outbox.setEventType(OrderEventType.ORDER_REFUND_FINALIZED.value());
        outbox.setExchange(MqConstants.EXCHANGE_ORDER);
        outbox.setRoutingKey(MqConstants.ROUTING_KEY_ORDER_REFUND_FINALIZED);
        outbox.setStatus(OutboxEventStatus.PENDING.value());
        outbox.setRetryCount(0);
        try {
            outbox.setPayload(MAPPER.writeValueAsString(payload));
        } catch (JsonProcessingException e) {
            throw new IllegalStateException(
                    "order.refund.finalized payload 序列化失敗 orderNo=" + orderNo, e);
        }
        orderOutboxMapper.insert(outbox);

        log.info("OrderRefundFinalizedOutboxWriter.enqueued",
                "退款落定事件已入 outbox, refundSource=" + refundSource.value()
                        + ", refundRef=" + refundRef
                        + ", refundAmount=" + refundAmount
                        + ", cumulativeRefundAmount=" + cumulative,
                "orderNo", orderNo);
    }

    private static String str(Long v) {
        return v == null ? null : String.valueOf(v);
    }

    private static String blankToNull(String v) {
        return (v == null || v.isBlank()) ? null : v;
    }
}
