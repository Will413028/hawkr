package io.github.will413028.hawkr.common.obs.config;

import org.springframework.boot.actuate.autoconfigure.tracing.OpenTelemetryAutoConfiguration;
import org.springframework.boot.autoconfigure.AutoConfiguration;

@AutoConfiguration(after = OpenTelemetryAutoConfiguration.class)
class AaPullsOtelFirstAutoConfiguration {
}
