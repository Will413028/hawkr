package io.github.will413028.hawkr.aftersales.service;

public interface AfterSalesEventPublisher {
    void publishCancelCompleted(String orderNo, Long cancelId);

    void publishAppealSubmitted(String caseNo, String orderNo, Long buyerId, Long storeId, String reason);

    void publishPlatformDecisionMade(String caseNo, String orderNo, Long buyerId, Long storeId,
                                      String outcome, Long refundAmount);

    void publishCaseAutoRejected(String caseNo, String orderNo, Long buyerId,
                                  Long storeId, int originalDeadlineHours);

    void publishCaseAutoEscalated(String caseNo, String orderNo, Long buyerId,
                                   Long storeId, int originalDeadlineHours);

    void publishCaseTransition(String routingKey, String eventType,
                                String caseNo, String orderNo,
                                Long buyerId, Long storeId,
                                String actor);

    void publishCaseTransitionWithContext(String routingKey, String eventType,
                                           String caseNo, String orderNo,
                                           Long buyerId, Long storeId,
                                           String actor,
                                           java.util.Map<String, Object> extraPayload);

    boolean tryPublishCancelCompleted(String orderNo, Long cancelId);

    EventPrincipals resolveEventPrincipals(Long storeId, Long buyerId);

    EventPrincipals resolveEventPrincipalsBestEffort(Long storeId, Long buyerId);

    boolean tryPublishCaseAutoRejected(String caseNo, String orderNo, Long buyerId,
                                        Long storeId, int originalDeadlineHours,
                                        EventPrincipals principals);

    boolean tryPublishCaseAutoEscalated(String caseNo, String orderNo, Long buyerId,
                                         Long storeId, int originalDeadlineHours,
                                         EventPrincipals principals);

    boolean tryPublishCaseTransitionWithContext(String routingKey, String eventType,
                                                 String caseNo, String orderNo,
                                                 Long buyerId, Long storeId,
                                                 String actor,
                                                 java.util.Map<String, Object> extraPayload);

    boolean tryPublishCaseTransitionWithContext(String routingKey, String eventType,
                                                 String caseNo, String orderNo,
                                                 Long buyerId, Long storeId,
                                                 String actor,
                                                 java.util.Map<String, Object> extraPayload,
                                                 EventPrincipals principals);
}
