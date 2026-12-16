package io.github.will413028.hawkr.aftersales.mq;

import io.github.will413028.hawkr.aftersales.mq.payload.AppealSubmittedPayload;
import io.github.will413028.hawkr.aftersales.mq.payload.CancelCompletedPayload;
import io.github.will413028.hawkr.aftersales.mq.payload.CaseAutoEscalatedPayload;
import io.github.will413028.hawkr.aftersales.mq.payload.CaseAutoRejectedPayload;
import io.github.will413028.hawkr.aftersales.mq.payload.CaseTransitionPayload;
import io.github.will413028.hawkr.aftersales.mq.payload.PlatformDecisionMadePayload;
import io.github.will413028.hawkr.aftersales.mq.payload.RefundCompletedPayload;
import io.github.will413028.hawkr.aftersales.mq.payload.SellerAfterSaleUpdatedPayload;
import io.github.will413028.hawkr.aftersales.service.AfterSalesEventPublisher;
import io.github.will413028.hawkr.aftersales.service.EventPrincipals;
import io.github.will413028.hawkr.aftersales.service.PrincipalResolutionFailedException;
import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.AfterSalePlatformDecisionOutcome;
import io.github.will413028.hawkr.common.utils.code.AfterSalesEventType;
import io.github.will413028.hawkr.common.utils.code.SellerWorkspaceEventType;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.stereotype.Component;

import java.time.format.DateTimeFormatter;
import java.util.Map;

@Component
public class AfterSalesEventPublisherImpl implements AfterSalesEventPublisher {
    private static final ObsLogger log = ObsLogger.forClass(AfterSalesEventPublisherImpl.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final ObsRabbitPublisher obsRabbitPublisher;
    private final io.github.will413028.hawkr.aftersales.grpc.client.SellerGrpcClient sellerGrpcClient;
    private final io.github.will413028.hawkr.aftersales.grpc.client.BuyerGrpcClient buyerGrpcClient;

    public AfterSalesEventPublisherImpl(ObsRabbitPublisher obsRabbitPublisher,
                                         io.github.will413028.hawkr.aftersales.grpc.client.SellerGrpcClient sellerGrpcClient,
                                         io.github.will413028.hawkr.aftersales.grpc.client.BuyerGrpcClient buyerGrpcClient) {
        this.obsRabbitPublisher = obsRabbitPublisher;
        this.sellerGrpcClient = sellerGrpcClient;
        this.buyerGrpcClient = buyerGrpcClient;
    }

    @Override
    public void publishCancelCompleted(String orderNo, Long cancelId) {
        publish(MqConstants.EXCHANGE_AFTERSALES,
                AfterSalesEventType.CANCEL_COMPLETED.value(),
                buildCancelCompletedPayload(orderNo, cancelId),
                MqConstants.EVENT_TYPE_AFTERSALES_CANCEL_COMPLETED,
                orderNo);
    }

    @Override
    public boolean tryPublishCancelCompleted(String orderNo, Long cancelId) {
        try {
            return tryPublish(MqConstants.EXCHANGE_AFTERSALES,
                    AfterSalesEventType.CANCEL_COMPLETED.value(),
                    buildCancelCompletedPayload(orderNo, cancelId),
                    MqConstants.EVENT_TYPE_AFTERSALES_CANCEL_COMPLETED,
                    orderNo);
        } catch (Exception e) {
            log.error("AfterSalesEventPublisherImpl.tryPublishCancelCompleted.error",
                    "payload 組裝失敗, orderNo=" + orderNo + ", cancelId=" + cancelId, e);
            return false;
        }
    }

    private CancelCompletedPayload buildCancelCompletedPayload(String orderNo, Long cancelId) {
        return new CancelCompletedPayload(
                orderNo,
                cancelId != null ? String.valueOf(cancelId) : null,
                nowIso8601());
    }

    public void publishRefundCompleted(String caseNo, String orderNo, Long storeId, Long buyerId,
                                        AfterSalePlatformDecisionOutcome outcome,
                                        Long refundAmount, String paymentMethod, String externalRefId) {
        if (outcome == null) {
            throw new IllegalArgumentException(
                    "publishRefundCompleted: outcome 為必填，caseNo=" + caseNo + ", orderNo=" + orderNo);
        }
        if (outcome == AfterSalePlatformDecisionOutcome.REJECT_APPEAL) {
            throw new IllegalArgumentException(
                    "publishRefundCompleted: REJECT_APPEAL 不應觸發 refund.completed，caseNo=" + caseNo);
        }
        EventPrincipals principals = resolveBestEffort(storeId, buyerId);
        publishCaseEvent(AfterSalesEventType.REFUND_COMPLETED.value(),
                buildRefundCompletedPayload(caseNo, orderNo, storeId, buyerId, outcome,
                        refundAmount, paymentMethod, externalRefId, principals),
                MqConstants.EVENT_TYPE_AFTERSALES_REFUND_COMPLETED,
                storeId, orderNo, caseNo);
    }

    public boolean tryPublishRefundCompleted(String caseNo, String orderNo, Long storeId, Long buyerId,
                                              AfterSalePlatformDecisionOutcome outcome,
                                              Long refundAmount, String paymentMethod, String externalRefId,
                                              EventPrincipals principals) {
        if (outcome == null) {
            throw new IllegalArgumentException(
                    "tryPublishRefundCompleted: outcome 為必填，caseNo=" + caseNo + ", orderNo=" + orderNo);
        }
        if (outcome == AfterSalePlatformDecisionOutcome.REJECT_APPEAL) {
            throw new IllegalArgumentException(
                    "tryPublishRefundCompleted: REJECT_APPEAL 不應觸發 refund.completed，caseNo=" + caseNo);
        }
        try {
            return tryPublishCaseEvent(AfterSalesEventType.REFUND_COMPLETED.value(),
                    buildRefundCompletedPayload(caseNo, orderNo, storeId, buyerId, outcome,
                            refundAmount, paymentMethod, externalRefId, principals),
                    MqConstants.EVENT_TYPE_AFTERSALES_REFUND_COMPLETED,
                    storeId, orderNo, caseNo);
        } catch (Exception e) {
            log.error("AfterSalesEventPublisherImpl.tryPublishRefundCompleted.error",
                    "payload 組裝失敗, caseNo=" + caseNo + ", orderNo=" + orderNo, e);
            return false;
        }
    }

    private RefundCompletedPayload buildRefundCompletedPayload(
            String caseNo, String orderNo, Long storeId, Long buyerId,
            AfterSalePlatformDecisionOutcome outcome,
            Long refundAmount, String paymentMethod, String externalRefId,
            EventPrincipals principals) {
        Long resolvedSellerAccountId = principals.sellerAccountId();
        return new RefundCompletedPayload(
                caseNo,
                orderNo,
                outcome.value(),
                refundAmount != null ? String.valueOf(refundAmount) : null,
                paymentMethod,
                externalRefId,
                nowIso8601(),
                "system",
                resolvedSellerAccountId != null ? String.valueOf(resolvedSellerAccountId) : null,
                storeId != null ? String.valueOf(storeId) : null,
                buyerId != null ? String.valueOf(buyerId) : null,
                String.valueOf(principals.notifyBuyerAccountId()));
    }

    @Override
    public void publishAppealSubmitted(String caseNo, String orderNo, Long buyerId, Long storeId, String reason) {
        EventPrincipals principals = resolveBestEffort(storeId, buyerId);
        Long resolvedSellerAccountId = principals.sellerAccountId();
        Long notifyBuyerAccountId = principals.notifyBuyerAccountId();
        AppealSubmittedPayload payload = new AppealSubmittedPayload(
                caseNo,
                orderNo,
                buyerId != null ? String.valueOf(buyerId) : null,
                String.valueOf(notifyBuyerAccountId),
                resolvedSellerAccountId != null ? String.valueOf(resolvedSellerAccountId) : null,
                storeId != null ? String.valueOf(storeId) : null,
                reason,
                nowIso8601());

        publishCaseEvent(AfterSalesEventType.APPEAL_SUBMITTED.value(),
                payload,
                MqConstants.EVENT_TYPE_AFTERSALES_APPEAL_SUBMITTED,
                storeId, orderNo, caseNo);
    }

    @Override
    public void publishCaseAutoRejected(String caseNo, String orderNo, Long buyerId,
                                         Long storeId, int originalDeadlineHours) {
        EventPrincipals principals = resolveBestEffort(storeId, buyerId);
        publishCaseEvent(AfterSalesEventType.CASE_AUTO_REJECTED.value(),
                buildCaseAutoRejectedPayload(caseNo, orderNo, buyerId, originalDeadlineHours, principals),
                MqConstants.EVENT_TYPE_AFTERSALES_CASE_AUTO_REJECTED,
                storeId, orderNo, caseNo);
    }

    @Override
    public boolean tryPublishCaseAutoRejected(String caseNo, String orderNo, Long buyerId,
                                               Long storeId, int originalDeadlineHours,
                                               EventPrincipals principals) {
        try {
            return tryPublishCaseEvent(AfterSalesEventType.CASE_AUTO_REJECTED.value(),
                    buildCaseAutoRejectedPayload(caseNo, orderNo, buyerId, originalDeadlineHours, principals),
                    MqConstants.EVENT_TYPE_AFTERSALES_CASE_AUTO_REJECTED,
                    storeId, orderNo, caseNo);
        } catch (Exception e) {
            log.error("AfterSalesEventPublisherImpl.tryPublishCaseAutoRejected.error",
                    "payload 組裝失敗, caseNo=" + caseNo + ", orderNo=" + orderNo, e);
            return false;
        }
    }

    private CaseAutoRejectedPayload buildCaseAutoRejectedPayload(String caseNo, String orderNo, Long buyerId,
                                                                  int originalDeadlineHours,
                                                                  EventPrincipals principals) {
        Long resolvedSellerAccountId = principals.sellerAccountId();
        Long notifyBuyerAccountId = principals.notifyBuyerAccountId();
        return new CaseAutoRejectedPayload(
                caseNo,
                orderNo,
                String.valueOf(buyerId),
                String.valueOf(notifyBuyerAccountId),
                String.valueOf(resolvedSellerAccountId),
                String.valueOf(originalDeadlineHours),
                "system",
                "PROCESS_TIMEOUT",
                nowIso8601());
    }

    @Override
    public void publishCaseAutoEscalated(String caseNo, String orderNo, Long buyerId,
                                          Long storeId, int originalDeadlineHours) {
        EventPrincipals principals = resolveBestEffort(storeId, buyerId);
        publishCaseEvent(AfterSalesEventType.CASE_AUTO_ESCALATED.value(),
                buildCaseAutoEscalatedPayload(caseNo, orderNo, buyerId, storeId, originalDeadlineHours, principals),
                MqConstants.EVENT_TYPE_AFTERSALES_CASE_AUTO_ESCALATED,
                storeId, orderNo, caseNo);
    }

    @Override
    public boolean tryPublishCaseAutoEscalated(String caseNo, String orderNo, Long buyerId,
                                                Long storeId, int originalDeadlineHours,
                                                EventPrincipals principals) {
        try {
            return tryPublishCaseEvent(AfterSalesEventType.CASE_AUTO_ESCALATED.value(),
                    buildCaseAutoEscalatedPayload(caseNo, orderNo, buyerId, storeId, originalDeadlineHours, principals),
                    MqConstants.EVENT_TYPE_AFTERSALES_CASE_AUTO_ESCALATED,
                    storeId, orderNo, caseNo);
        } catch (Exception e) {
            log.error("AfterSalesEventPublisherImpl.tryPublishCaseAutoEscalated.error",
                    "payload 組裝失敗, caseNo=" + caseNo + ", orderNo=" + orderNo, e);
            return false;
        }
    }

    private CaseAutoEscalatedPayload buildCaseAutoEscalatedPayload(String caseNo, String orderNo, Long buyerId,
                                                                    Long storeId,
                                                                    int originalDeadlineHours,
                                                                    EventPrincipals principals) {
        Long resolvedSellerAccountId = principals.sellerAccountId();
        Long notifyBuyerAccountId = principals.notifyBuyerAccountId();
        return new CaseAutoEscalatedPayload(
                caseNo,
                orderNo,
                String.valueOf(buyerId),
                String.valueOf(notifyBuyerAccountId),
                String.valueOf(resolvedSellerAccountId),
                storeId != null ? String.valueOf(storeId) : null,
                String.valueOf(originalDeadlineHours),
                "system",
                "PROCESS_TIMEOUT",
                nowIso8601());
    }

    @Override
    public void publishCaseTransition(String routingKey, String eventType,
                                       String caseNo, String orderNo,
                                       Long buyerId, Long storeId,
                                       String actor) {
        publishCaseTransitionWithContext(routingKey, eventType, caseNo, orderNo,
                buyerId, storeId, actor, null);
    }

    @Override
    public void publishCaseTransitionWithContext(String routingKey, String eventType,
                                                  String caseNo, String orderNo,
                                                  Long buyerId, Long storeId,
                                                  String actor,
                                                  Map<String, Object> extraPayload) {
        EventPrincipals principals = resolveBestEffort(storeId, buyerId);
        publishCaseEvent(routingKey,
                buildCaseTransitionPayload(caseNo, orderNo, buyerId, storeId, actor, extraPayload, principals),
                eventType, storeId, orderNo, caseNo);
    }

    @Override
    public boolean tryPublishCaseTransitionWithContext(String routingKey, String eventType,
                                                        String caseNo, String orderNo,
                                                        Long buyerId, Long storeId,
                                                        String actor,
                                                        Map<String, Object> extraPayload) {
        return tryPublishCaseTransitionWithContext(routingKey, eventType, caseNo, orderNo,
                buyerId, storeId, actor, extraPayload, resolveBestEffort(storeId, buyerId));
    }

    @Override
    public boolean tryPublishCaseTransitionWithContext(String routingKey, String eventType,
                                                        String caseNo, String orderNo,
                                                        Long buyerId, Long storeId,
                                                        String actor,
                                                        Map<String, Object> extraPayload,
                                                        EventPrincipals principals) {
        try {
            return tryPublishCaseEvent(routingKey,
                    buildCaseTransitionPayload(caseNo, orderNo, buyerId, storeId, actor, extraPayload, principals),
                    eventType, storeId, orderNo, caseNo);
        } catch (Exception e) {
            log.error("AfterSalesEventPublisherImpl.tryPublishCaseTransitionWithContext.error",
                    "payload 組裝失敗, eventType=" + eventType + ", caseNo=" + caseNo, e);
            return false;
        }
    }

    private CaseTransitionPayload buildCaseTransitionPayload(String caseNo, String orderNo,
                                                              Long buyerId,
                                                              Long storeId,
                                                              String actor,
                                                              Map<String, Object> extraPayload,
                                                              EventPrincipals principals) {
        Long resolvedSellerAccountId = principals.sellerAccountId();
        Long notifyBuyerAccountId = principals.notifyBuyerAccountId();
        return new CaseTransitionPayload(
                caseNo,
                orderNo,
                buyerId != null ? String.valueOf(buyerId) : null,
                String.valueOf(notifyBuyerAccountId),
                resolvedSellerAccountId != null ? String.valueOf(resolvedSellerAccountId) : null,
                storeId != null ? String.valueOf(storeId) : null,
                actor,
                nowIso8601(),
                extraPayload);
    }

    @Override
    public void publishPlatformDecisionMade(String caseNo, String orderNo, Long buyerId, Long storeId,
                                             String outcome, Long refundAmount) {
        EventPrincipals principals = resolveBestEffort(storeId, buyerId);
        Long resolvedSellerAccountId = principals.sellerAccountId();
        Long notifyBuyerAccountId = principals.notifyBuyerAccountId();
        PlatformDecisionMadePayload payload = new PlatformDecisionMadePayload(
                caseNo,
                orderNo,
                buyerId != null ? String.valueOf(buyerId) : null,
                String.valueOf(notifyBuyerAccountId),
                resolvedSellerAccountId != null ? String.valueOf(resolvedSellerAccountId) : null,
                storeId != null ? String.valueOf(storeId) : null,
                outcome,
                refundAmount != null ? String.valueOf(refundAmount) : null,
                nowIso8601());

        publishCaseEvent(AfterSalesEventType.PLATFORM_DECISION_MADE.value(),
                payload,
                MqConstants.EVENT_TYPE_AFTERSALES_PLATFORM_DECISION_MADE,
                storeId, orderNo, caseNo);
    }

    @Override
    public EventPrincipals resolveEventPrincipals(Long storeId, Long buyerId) {
        Long sellerAccountId = sellerGrpcClient.resolveAccountIdForStore(storeId);
        if (storeId != null && sellerAccountId == null) {
            throw new PrincipalResolutionFailedException("store_id -> seller account_id", storeId);
        }

        if (buyerId == null) {
            return new EventPrincipals(sellerAccountId, 0L);
        }
        try {
            Long notifyBuyerAccountId = buyerGrpcClient.resolvePrincipals(java.util.List.of(buyerId))
                    .principalOrZero(buyerId, "buyer_id");
            return new EventPrincipals(sellerAccountId, notifyBuyerAccountId);
        } catch (Exception e) {
            throw new PrincipalResolutionFailedException("buyer_id -> notify account_id", buyerId, e);
        }
    }

    private EventPrincipals resolveBestEffort(Long storeId, Long buyerId) {
        return new EventPrincipals(
                sellerGrpcClient.resolveAccountIdForStore(storeId),
                resolveNotifyBuyerAccountId(buyerId));
    }

    @Override
    public EventPrincipals resolveEventPrincipalsBestEffort(Long storeId, Long buyerId) {
        return resolveBestEffort(storeId, buyerId);
    }

    private void publishCaseEvent(String routingKey, Object payload, String eventType,
                                   Long storeId, String orderNo, String caseNo) {
        publish(MqConstants.EXCHANGE_AFTERSALES, routingKey, payload, eventType, orderNo);
        emitSellerAfterSaleUpdated(storeId, orderNo, caseNo);
    }

    private boolean tryPublishCaseEvent(String routingKey, Object payload, String eventType,
                                         Long storeId, String orderNo, String caseNo) {
        boolean ok = tryPublish(MqConstants.EXCHANGE_AFTERSALES, routingKey, payload, eventType, orderNo);
        emitSellerAfterSaleUpdated(storeId, orderNo, caseNo);
        return ok;
    }

    private void emitSellerAfterSaleUpdated(Long storeId, String orderNo, String caseNo) {
        if (storeId == null || storeId <= 0) {
            return;
        }
        SellerAfterSaleUpdatedPayload payload = new SellerAfterSaleUpdatedPayload(
                storeId, orderNo, caseNo, "after_sale", null, nowIso8601());
        publish(MqConstants.EXCHANGE_SELLER_WORKSPACE,
                MqConstants.ROUTING_KEY_SELLER_AFTER_SALE_UPDATED,
                payload,
                SellerWorkspaceEventType.SELLER_AFTER_SALE_UPDATED.value(),
                orderNo);
    }

    private void publish(String exchange, String routingKey, Object payload,
                          String eventType, String orderNo) {
        tryPublish(exchange, routingKey, payload, eventType, orderNo);
    }

    private boolean tryPublish(String exchange, String routingKey, Object payload,
                                String eventType, String orderNo) {
        try {
            byte[] body = MAPPER.writeValueAsBytes(payload);
            obsRabbitPublisher.publish(exchange, routingKey, body, eventType);
            log.info("AfterSalesEventPublisherImpl.publish.success",
                    "事件發布成功, eventType=" + eventType, "orderNo", orderNo);
            return true;
        } catch (Exception e) {
            log.error("AfterSalesEventPublisherImpl.publish.error",
                    "事件發布失敗, eventType=" + eventType + ", orderNo=" + orderNo, e);
            return false;
        }
    }

    private static String nowIso8601() {
        return DateTimeUtils.nowUtc().format(DateTimeFormatter.ISO_LOCAL_DATE_TIME);
    }

    private Long resolveNotifyBuyerAccountId(Long buyerId) {
        if (buyerId == null) {
            return 0L;
        }
        try {
            return buyerGrpcClient.resolvePrincipals(java.util.List.of(buyerId))
                    .principalOrZero(buyerId, "buyer_id");
        } catch (Exception e) {
            log.error("AfterSalesEventPublisherImpl.resolveNotifyBuyerAccountId.error",
                    "buyer_id -> account_id 解析失敗，買家通知將帶 0，buyerId=" + buyerId, e);
            return 0L;
        }
    }
}
