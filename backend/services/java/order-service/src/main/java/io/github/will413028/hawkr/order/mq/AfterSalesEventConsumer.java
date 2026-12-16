package io.github.will413028.hawkr.order.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.mq.MqErrorHandler;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AfterSalePlatformDecisionOutcome;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import io.github.will413028.hawkr.order.service.OrderCountdownService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.amqp.support.AmqpHeaders;
import org.springframework.messaging.handler.annotation.Header;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.nio.charset.StandardCharsets;

@Component
public class AfterSalesEventConsumer {
    private static final ObsLogger log = ObsLogger.forClass(AfterSalesEventConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final AfterSalesRefundEventHandler refundEventHandler;
    private final SellerCancelRefundTxHandler sellerCancelRefundTxHandler;
    private final OrderCountdownService countdownService;

    public AfterSalesEventConsumer(AfterSalesRefundEventHandler refundEventHandler,
                                    SellerCancelRefundTxHandler sellerCancelRefundTxHandler,
                                    OrderCountdownService countdownService) {
        this.refundEventHandler = refundEventHandler;
        this.sellerCancelRefundTxHandler = sellerCancelRefundTxHandler;
        this.countdownService = countdownService;
    }

    @RabbitListener(queues = MqConstants.QUEUE_ORDER_AFTERSALES_REFUND_COMPLETED, containerFactory = "manualAckContainerFactory")
    public void onRefundCompleted(org.springframework.amqp.core.Message message, Channel channel,
                                   @Header(AmqpHeaders.DELIVERY_TAG) long deliveryTag) throws IOException {
        String body = new String(message.getBody(), StandardCharsets.UTF_8);

        try {
            JsonNode payload = MAPPER.readTree(body);
            String orderNo = payload.path("order_no").asText("");
            String refundOutcome = payload.path("refund_outcome").asText("");
            String refundAmountStr = payload.path("refund_amount").asText("0");
            String externalRefId = payload.path("external_ref_id").asText("");
            String caseNo = payload.path("case_no").asText("");

            if (orderNo.isEmpty()) {
                log.error("AfterSalesEventConsumer.refundCompleted.invalid", "orderNo 為空");
                channel.basicAck(deliveryTag, false);
                return;
            }

            long refundAmount;
            try {
                refundAmount = Long.parseLong(refundAmountStr);
            } catch (NumberFormatException e) {
                throw new IllegalStateException(
                        "refund.completed payload 的 refund_amount 非合法數字: '" + refundAmountStr
                                + "'，orderNo=" + orderNo + "; caseNo=" + caseNo, e);
            }

            if (refundOutcome.isEmpty() || !AfterSalePlatformDecisionOutcome.isValidValue(refundOutcome)) {
                throw new IllegalStateException(
                        "refund.completed payload 缺少或不合法的 refund_outcome: '" + refundOutcome
                                + "'，orderNo=" + orderNo + "; caseNo=" + caseNo);
            }
            AfterSalePlatformDecisionOutcome outcome = AfterSalePlatformDecisionOutcome.fromValue(refundOutcome);
            if (outcome == AfterSalePlatformDecisionOutcome.REJECT_APPEAL) {
                throw new IllegalStateException(
                        "refund.completed payload 不應帶 REJECT_APPEAL outcome, orderNo=" + orderNo
                                + "; caseNo=" + caseNo);
            }
            if (outcome == AfterSalePlatformDecisionOutcome.PARTIAL_REFUND && refundAmount <= 0) {
                throw new IllegalStateException(
                        "refund.completed PARTIAL_REFUND 但 refund_amount<=0: " + refundAmount
                                + "，orderNo=" + orderNo + "; caseNo=" + caseNo);
            }

            refundEventHandler.handleRefundCompleted(orderNo, outcome, refundAmount, externalRefId, caseNo);

            countdownService.tryResume(orderNo, AfterSalesEventType.REFUND_COMPLETED.value());

            log.info("AfterSalesEventConsumer.refundCompleted.done",
                    "售後退款完成事件處理完畢, refundOutcome=" + refundOutcome, "orderNo", orderNo);
            channel.basicAck(deliveryTag, false);
        } catch (Exception e) {
            log.error("AfterSalesEventConsumer.refundCompleted.error", "處理售後退款完成事件失敗", e);
            MqErrorHandler.handleFailure(message, channel, deliveryTag, "AfterSalesEventConsumer", e);
        }
    }

    @RabbitListener(queues = MqConstants.QUEUE_ORDER_AFTERSALES_CANCEL_COMPLETED, containerFactory = "manualAckContainerFactory")
    public void onCancelCompleted(org.springframework.amqp.core.Message message, Channel channel,
                                   @Header(AmqpHeaders.DELIVERY_TAG) long deliveryTag) throws IOException {
        String body = new String(message.getBody(), StandardCharsets.UTF_8);

        try {
            JsonNode payload = MAPPER.readTree(body);
            String orderNo = payload.path("order_no").asText("");
            String cancelId = payload.path("cancel_id").asText("");

            if (orderNo.isEmpty()) {
                log.error("AfterSalesEventConsumer.cancelCompleted.invalid", "orderNo 為空");
                channel.basicAck(deliveryTag, false);
                return;
            }

            sellerCancelRefundTxHandler.handleCancelCompleted(orderNo, cancelId);

            log.info("AfterSalesEventConsumer.cancelCompleted.done",
                    "售後取消完成事件處理完畢, cancelId=" + cancelId, "orderNo", orderNo);
            channel.basicAck(deliveryTag, false);
        } catch (Exception e) {
            log.error("AfterSalesEventConsumer.cancelCompleted.error", "處理售後取消完成事件失敗", e);
            MqErrorHandler.handleFailure(message, channel, deliveryTag, "AfterSalesEventConsumer", e);
        }
    }
}
