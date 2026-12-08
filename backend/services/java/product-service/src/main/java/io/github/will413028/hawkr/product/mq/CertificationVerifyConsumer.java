package io.github.will413028.hawkr.product.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.mq.MqErrorHandler;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationGovVerifyState;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationStatus;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity;
import io.github.will413028.hawkr.product.repository.ProductCertificationApplicationRepository;
import io.github.will413028.hawkr.product.service.ProductCertificationApplicationService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.amqp.support.AmqpHeaders;
import org.springframework.messaging.handler.annotation.Header;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Optional;

@Component
public class CertificationVerifyConsumer {
    private static final ObsLogger log = ObsLogger.forClass(CertificationVerifyConsumer.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final String CONSUMER_NAME = "CertificationVerifyConsumer";

    private final ProductCertificationApplicationRepository applicationRepository;
    private final ProductCertificationApplicationService applicationService;

    public CertificationVerifyConsumer(ProductCertificationApplicationRepository applicationRepository,
                                       ProductCertificationApplicationService applicationService) {
        this.applicationRepository = applicationRepository;
        this.applicationService = applicationService;
    }

    @RabbitListener(queues = MqConstants.QUEUE_PRODUCT_CERTIFICATION_VERIFY,
                    containerFactory = "manualAckContainerFactory")
    public void onCertificationVerifyRequested(Message message, Channel channel,
                                               @Header(AmqpHeaders.DELIVERY_TAG) long deliveryTag)
            throws IOException {
        String applicationIdRaw = "unknown";
        try {
            JsonNode root = MAPPER.readTree(new String(message.getBody(), StandardCharsets.UTF_8));
            applicationIdRaw = root.path("application_id").asText("");
            if (applicationIdRaw.isEmpty()) {
                log.warn("CertificationVerifyConsumer.invalid", "payload 缺 application_id，丟棄訊息");
                channel.basicAck(deliveryTag, false);
                return;
            }
            long applicationId = Long.parseLong(applicationIdRaw);

            Optional<ProductCertificationApplicationEntity> found =
                    applicationRepository.findById(applicationId);
            if (found.isEmpty()) {
                log.warn("CertificationVerifyConsumer.notFound", "認證申請不存在，丟棄訊息",
                        "application_id", applicationIdRaw);
                channel.basicAck(deliveryTag, false);
                return;
            }

            if (!ProductCertificationStatus.SUBMITTED.value().equals(found.get().getStatus())) {
                log.info("CertificationVerifyConsumer.skipNotSubmitted",
                        "申請已離開 SUBMITTED，略過背景查驗 status=" + found.get().getStatus(),
                        "application_id", applicationIdRaw);
                channel.basicAck(deliveryTag, false);
                return;
            }

            ProductCertificationApplicationEntity verified =
                    applicationService.runBackgroundVerify(applicationId);

            boolean approved = false;
            if (isAutoApproveCandidate(verified)) {
                approved = applicationService.approveBySystem(applicationId);
            }

            log.info("CertificationVerifyConsumer.onCertificationVerifyRequested.success",
                    "背景查驗完成 govVerifyState=" + verified.getGovVerifyState()
                            + " autoApproved=" + approved,
                    "application_id", applicationIdRaw);
            channel.basicAck(deliveryTag, false);

        } catch (Exception e) {
            log.error("CertificationVerifyConsumer.onCertificationVerifyRequested.error",
                    "背景查驗失敗，application_id=" + applicationIdRaw, e);
            MqErrorHandler.handleFailure(message, channel, deliveryTag, CONSUMER_NAME, e);
        }
    }

    private boolean isAutoApproveCandidate(ProductCertificationApplicationEntity app) {
        return ProductCertificationGovVerifyState.VERIFIED.value().equals(app.getGovVerifyState())
                && !Boolean.TRUE.equals(app.getRequiresManualReview());
    }
}
