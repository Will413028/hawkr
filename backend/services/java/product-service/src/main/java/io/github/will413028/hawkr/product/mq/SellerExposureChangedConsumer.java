package io.github.will413028.hawkr.product.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.mq.MqErrorHandler;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.mq.dto.SellerExposureChangedPayload;
import io.github.will413028.hawkr.product.service.StoreExposureService;
import com.rabbitmq.client.Channel;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.rabbit.annotation.RabbitListener;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.nio.charset.StandardCharsets;

@Component
public class SellerExposureChangedConsumer {
    private static final ObsLogger log = ObsLogger.forClass(SellerExposureChangedConsumer.class);

    private final StoreExposureService storeExposureService;

    public SellerExposureChangedConsumer(StoreExposureService storeExposureService) {
        this.storeExposureService = storeExposureService;
    }

    @RabbitListener(
        queues = MqConstants.QUEUE_PRODUCT_SELLER_EXPOSURE_CHANGED,
        containerFactory = "manualAckContainerFactory"
    )
    public void onSellerExposureChanged(Message message, Channel channel) throws IOException {
        long deliveryTag = message.getMessageProperties().getDeliveryTag();
        String body = new String(message.getBody(), StandardCharsets.UTF_8);

        SellerExposureChangedPayload payload;
        try {
            payload = SellerExposureChangedPayload.parse(body);
        } catch (IllegalArgumentException e) {
            log.warn("SellerExposureChangedConsumer.parse.fail",
                    "payload 格式錯誤，進 DLQ body=" + body + " error=" + e.getMessage());
            channel.basicNack(deliveryTag, false, false);
            return;
        }

        try {
            storeExposureService.apply(payload.storeId(), payload.exposable(), payload.exposureVersion());
            channel.basicAck(deliveryTag, false);
        } catch (Exception e) {
            log.error("SellerExposureChangedConsumer.handle.fail", "處理失敗 body=" + body, e);
            MqErrorHandler.handleFailure(message, channel, deliveryTag, "SellerExposureChangedConsumer", e);
        }
    }
}
