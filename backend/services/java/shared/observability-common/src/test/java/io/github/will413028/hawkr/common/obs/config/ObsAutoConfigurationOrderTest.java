package io.github.will413028.hawkr.common.obs.config;

import static org.assertj.core.api.Assertions.assertThat;

import io.opentelemetry.api.trace.propagation.W3CTraceContextPropagator;
import io.opentelemetry.context.propagation.TextMapPropagator;
import io.opentelemetry.api.OpenTelemetry;
import io.opentelemetry.api.trace.Tracer;
import io.opentelemetry.sdk.resources.Resource;
import org.junit.jupiter.api.Test;
import org.springframework.amqp.rabbit.core.RabbitTemplate;
import org.springframework.boot.actuate.autoconfigure.tracing.OpenTelemetryAutoConfiguration;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.FilteredClassLoader;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;

class ObsAutoConfigurationOrderTest {
    @Test
    void obsPropagatorIsRegisteredBeforeSpringBootOpenTelemetryConfig() {
        new ApplicationContextRunner()
                .withClassLoader(new FilteredClassLoader(RabbitTemplate.class))
                .withBean(Resource.class, Resource::getDefault)
                .withBean(Tracer.class, () -> OpenTelemetry.noop().getTracer("test"))
                .withConfiguration(AutoConfigurations.of(
                        AaPullsOtelFirstAutoConfiguration.class,
                        OpenTelemetryAutoConfiguration.class,
                        ObsAutoConfiguration.class))
                .run(ctx -> {
                    assertThat(ctx).hasBean("obsTextMapPropagator");
                    assertThat(ctx).doesNotHaveBean("noopTextMapPropagator");
                    assertThat(ctx.getBean("obsTextMapPropagator", TextMapPropagator.class))
                            .isSameAs(W3CTraceContextPropagator.getInstance());
                });
    }
}
