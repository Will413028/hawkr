package io.github.will413028.hawkr.common.mq;

import com.rabbitmq.client.AMQP;
import com.rabbitmq.client.Channel;
import io.micrometer.core.instrument.Counter;
import io.micrometer.core.instrument.MeterRegistry;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.amqp.core.Message;
import org.springframework.amqp.core.MessageProperties;

import java.io.IOException;
import java.util.HashMap;
import java.util.Map;

public final class MqErrorHandler {
    private static final Logger log = LoggerFactory.getLogger(MqErrorHandler.class);
    private static final String RETRY_COUNT_HEADER = "x-retry-count";
    private static final int MAX_RETRY_COUNT = 3;

    private static volatile MeterRegistry meterRegistry;

    private MqErrorHandler() {}

    public static void setMeterRegistry(MeterRegistry registry) {
        meterRegistry = registry;
    }

    public static void handleFailure(Message message, Channel channel, long deliveryTag,
                                     String consumerName, Exception e) throws IOException {
        int retryCount = getRetryCount(message);
        String queueName = message.getMessageProperties().getConsumerQueue();

        if (retryCount >= MAX_RETRY_COUNT) {
            log.error("[{}] 超過最大重試次數({})，訊息進入 DLQ: {}",
                    consumerName, MAX_RETRY_COUNT, e.getMessage());
            recordOutcome(queueName, "dlq");
            channel.basicReject(deliveryTag, false);
        } else {
            log.warn("[{}] 消費失敗，將重試({}/{})：{}",
                    consumerName, retryCount + 1, MAX_RETRY_COUNT, e.getMessage());
            recordOutcome(queueName, "retry");
            channel.basicAck(deliveryTag, false);
            republishWithRetryCount(channel, queueName, message, retryCount + 1);
        }
    }

    private static void recordOutcome(String queueName, String outcome) {
        MeterRegistry registry = meterRegistry;
        if (registry == null) {
            return;
        }
        Counter.builder("mq_java_consume_failure_total")
                .tag("queue", queueName == null ? "unknown" : queueName)
                .tag("outcome", outcome)
                .register(registry)
                .increment();
    }

    private static int getRetryCount(Message message) {
        Object header = message.getMessageProperties().getHeader(RETRY_COUNT_HEADER);
        if (header instanceof Number) {
            return ((Number) header).intValue();
        }
        return 0;
    }

    private static void republishWithRetryCount(Channel channel, String queueName,
                                                 Message originalMessage, int retryCount) throws IOException {
        MessageProperties originalProps = originalMessage.getMessageProperties();
        Map<String, Object> headers = new HashMap<>();
        if (originalProps.getHeaders() != null) {
            headers.putAll(originalProps.getHeaders());
        }
        headers.put(RETRY_COUNT_HEADER, retryCount);

        AMQP.BasicProperties props = new AMQP.BasicProperties.Builder()
                .contentType(originalProps.getContentType())
                .deliveryMode(2)
                .headers(headers)
                .build();

        channel.basicPublish("", queueName, props, originalMessage.getBody());
    }
}
