package io.github.will413028.hawkr.product.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.obs.mq.ObsRabbitPublisher;
import io.github.will413028.hawkr.common.utils.code.ProductEventType;
import io.github.will413028.hawkr.product.mq.dto.ProductCertificationDecidedPayload;
import io.github.will413028.hawkr.product.mq.dto.ProductCertificationVerifyRequestedPayload;
import io.github.will413028.hawkr.product.mq.dto.ProductRestockPayload;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.stereotype.Component;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

@Component
public class ProductEventPublisher {
    private static final ObsLogger log = ObsLogger.forClass(ProductEventPublisher.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final ObsRabbitPublisher obsRabbitPublisher;

    public ProductEventPublisher(ObsRabbitPublisher obsRabbitPublisher) {
        this.obsRabbitPublisher = obsRabbitPublisher;
    }

    public void publishCertificationVerifyRequested(ProductCertificationVerifyRequestedPayload payload) {
        afterCommit("publishCertificationVerifyRequested",
                "application_id=" + payload.applicationId(),
                () -> doPublish(MqConstants.ROUTING_KEY_PRODUCT_CERTIFICATION_VERIFY_REQUESTED,
                        payload, payload.eventType(),
                        "publishCertificationVerifyRequested",
                        "application_id", payload.applicationId()));
    }

    public void publishCertificationApproved(ProductCertificationDecidedPayload payload) {
        publishDecided(MqConstants.ROUTING_KEY_PRODUCT_CERTIFICATION_APPROVED,
                "publishCertificationApproved", payload);
    }

    public void publishCertificationRejected(ProductCertificationDecidedPayload payload) {
        publishDecided(MqConstants.ROUTING_KEY_PRODUCT_CERTIFICATION_REJECTED,
                "publishCertificationRejected", payload);
    }

    public void publishCertificationRevoked(ProductCertificationDecidedPayload payload) {
        publishDecided(MqConstants.ROUTING_KEY_PRODUCT_CERTIFICATION_REVOKED,
                "publishCertificationRevoked", payload);
    }

    private void publishDecided(String routingKey, String action,
                                ProductCertificationDecidedPayload payload) {
        afterCommit(action, "application_id=" + payload.applicationId(),
                () -> doPublish(routingKey, payload, payload.eventType(), action,
                        "application_id", payload.applicationId()));
    }

    private void afterCommit(String action, String context, Runnable task) {
        if (TransactionSynchronizationManager.isSynchronizationActive()) {
            TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                @Override
                public void afterCommit() {
                    task.run();
                }
            });
            return;
        }
        log.warn("ProductEventPublisher." + action + ".noActiveTx",
                "Spring 事務同步未啟用，採 eager publish。caller 應確認在 @Transactional 邊界內呼叫 " + context);
        task.run();
    }

    private void doPublish(String routingKey, Object payload, String eventType,
                           String action, String logKey, String logValue) {
        try {
            byte[] body = MAPPER.writeValueAsBytes(payload);
            obsRabbitPublisher.publish(MqConstants.EXCHANGE_PRODUCT, routingKey, body, eventType);
            log.info("ProductEventPublisher." + action + ".success",
                    "商品認證事件發布成功 routingKey=" + routingKey + " " + logKey + "=" + logValue,
                    logKey, logValue);
        } catch (Exception e) {
            log.error("ProductEventPublisher." + action + ".error",
                    "商品認證事件發布失敗 routingKey=" + routingKey + " " + logKey + "=" + logValue, e);
        }
    }

    public void publishRestockAfterCommit(ProductRestockPayload payload) {
        if (TransactionSynchronizationManager.isSynchronizationActive()) {
            TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                @Override
                public void afterCommit() {
                    publishRestock(payload);
                }
            });
        } else {
            log.warn("ProductEventPublisher.publishRestock.noActiveTx",
                    "Spring 事務同步未啟用，採 eager publish。caller 應確認在 @Transactional 邊界內呼叫"
                            + " productId=" + payload.productId()
                            + " eventId=" + payload.eventId());
            publishRestock(payload);
        }
    }

    private void publishRestock(ProductRestockPayload payload) {
        try {
            byte[] body = MAPPER.writeValueAsBytes(payload);
            obsRabbitPublisher.publish(
                    MqConstants.EXCHANGE_PRODUCT,
                    MqConstants.ROUTING_KEY_PRODUCT_RESTOCK,
                    body,
                    ProductEventType.PRODUCT_RESTOCK.value());
            log.info("ProductEventPublisher.publishRestock.success",
                    "商品補貨事件發布成功 eventId=" + payload.eventId(),
                    "productId", payload.productId());
        } catch (Exception e) {
            log.error("ProductEventPublisher.publishRestock.error",
                    "商品補貨事件發布失敗 productId=" + payload.productId()
                            + " eventId=" + payload.eventId(),
                    e);
        }
    }
}
