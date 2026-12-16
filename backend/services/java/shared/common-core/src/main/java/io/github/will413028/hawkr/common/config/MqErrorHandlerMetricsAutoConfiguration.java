package io.github.will413028.hawkr.common.config;

import io.github.will413028.hawkr.common.mq.MqErrorHandler;
import io.micrometer.core.instrument.MeterRegistry;
import org.springframework.beans.factory.InitializingBean;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.context.annotation.Bean;

@AutoConfiguration(afterName = {
        "org.springframework.boot.actuate.autoconfigure.metrics.MetricsAutoConfiguration",
        "org.springframework.boot.actuate.autoconfigure.metrics.CompositeMeterRegistryAutoConfiguration"
})
@ConditionalOnClass(value = MeterRegistry.class, name = {
        "com.rabbitmq.client.AMQP",
        "com.rabbitmq.client.Channel",
        "org.springframework.amqp.core.Message",
        "org.springframework.amqp.core.MessageProperties"
})
public class MqErrorHandlerMetricsAutoConfiguration {
    @Bean
    @ConditionalOnBean(MeterRegistry.class)
    public InitializingBean mqErrorHandlerMeterRegistryBinder(MeterRegistry meterRegistry) {
        return () -> MqErrorHandler.setMeterRegistry(meterRegistry);
    }
}
