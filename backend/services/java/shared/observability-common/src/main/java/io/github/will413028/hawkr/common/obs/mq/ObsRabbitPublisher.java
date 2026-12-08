package io.github.will413028.hawkr.common.obs.mq;

import java.util.Map;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

import org.springframework.amqp.core.Message;
import org.springframework.amqp.core.MessageProperties;
import org.springframework.amqp.rabbit.connection.CorrelationData;
import org.springframework.amqp.rabbit.core.RabbitTemplate;

import io.github.will413028.hawkr.common.obs.context.ObsContext;
import io.github.will413028.hawkr.common.obs.context.ObsKeys;
import io.github.will413028.hawkr.common.obs.util.IdGenerator;
import io.github.will413028.hawkr.common.obs.util.Preconditions;

import io.opentelemetry.context.Context;
import io.opentelemetry.context.propagation.TextMapPropagator;
import io.opentelemetry.context.propagation.TextMapSetter;

public final class ObsRabbitPublisher {
    private final RabbitTemplate rabbitTemplate;
    private final ObsContext obsContext;
    private final TextMapPropagator propagator;

    public ObsRabbitPublisher(RabbitTemplate rabbitTemplate,
            ObsContext obsContext,
            TextMapPropagator propagator) {
        this.rabbitTemplate = rabbitTemplate;
        this.obsContext = obsContext;
        this.propagator = propagator;
    }

    public void publish(String exchange, String routingKey, byte[] body, String event) {
        Preconditions.requireNotBlank(event, "event must not be blank");

        String correlation = obsContext.getCorrelationIdOrNull();
        if (correlation == null) {
            correlation = IdGenerator.uuidV4Lower();
            obsContext.forceSetCorrelationId(correlation);
        }

        String request = obsContext.getRequestIdOrNull();

        final String finalCorrelation = correlation;
        final String finalRequest = request;

        rabbitTemplate.convertAndSend(exchange, routingKey, body, message -> {
            MessageProperties props = message.getMessageProperties();
            Map<String, Object> headers = props.getHeaders();

            headers.put(ObsKeys.HEADER_EVENT, event);
            headers.put(ObsKeys.HEADER_CORRELATION_ID, finalCorrelation);

            if (finalRequest != null) {
                headers.put(ObsKeys.HEADER_REQUEST_ID, finalRequest);
            }

            propagator.inject(Context.current(), headers, new HeadersSetter());

            return message;
        });
    }

    public void publish(String exchange, String routingKey, Message message, String event) {
        Preconditions.requireNotBlank(event, "event must not be blank");

        String correlation = obsContext.getCorrelationIdOrNull();
        if (correlation == null) {
            correlation = IdGenerator.uuidV4Lower();
            obsContext.forceSetCorrelationId(correlation);
        }

        String request = obsContext.getRequestIdOrNull();

        Map<String, Object> headers = message.getMessageProperties().getHeaders();
        headers.put(ObsKeys.HEADER_EVENT, event);
        headers.put(ObsKeys.HEADER_CORRELATION_ID, correlation);

        if (request != null) {
            headers.put(ObsKeys.HEADER_REQUEST_ID, request);
        }

        propagator.inject(Context.current(), headers, new HeadersSetter());

        rabbitTemplate.send(exchange, routingKey, message);
    }

    public boolean publishConfirmed(String exchange, String routingKey, byte[] body,
            String event, long timeoutMs) {
        Preconditions.requireNotBlank(event, "event must not be blank");

        String correlation = obsContext.getCorrelationIdOrNull();
        if (correlation == null) {
            correlation = IdGenerator.uuidV4Lower();
            obsContext.forceSetCorrelationId(correlation);
        }

        String request = obsContext.getRequestIdOrNull();

        final String finalCorrelation = correlation;
        final String finalRequest = request;

        CorrelationData correlationData = new CorrelationData(IdGenerator.uuidV4Lower());

        rabbitTemplate.convertAndSend(exchange, routingKey, body, message -> {
            MessageProperties props = message.getMessageProperties();
            Map<String, Object> headers = props.getHeaders();

            headers.put(ObsKeys.HEADER_EVENT, event);
            headers.put(ObsKeys.HEADER_CORRELATION_ID, finalCorrelation);

            if (finalRequest != null) {
                headers.put(ObsKeys.HEADER_REQUEST_ID, finalRequest);
            }

            propagator.inject(Context.current(), headers, new HeadersSetter());

            return message;
        }, correlationData);

        try {
            CorrelationData.Confirm confirm =
                    correlationData.getFuture().get(timeoutMs, TimeUnit.MILLISECONDS);
            if (confirm == null || !confirm.isAck()) {
                return false;
            }
            return correlationData.getReturned() == null;
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            return false;
        } catch (ExecutionException | TimeoutException ex) {
            return false;
        }
    }

    private static class HeadersSetter implements TextMapSetter<Map<String, Object>> {
        @Override
        public void set(Map<String, Object> carrier, String key, String value) {
            carrier.put(key, value);
        }
    }
}
