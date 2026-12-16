package io.github.will413028.hawkr.common.obs.health;

import java.util.List;

import org.springframework.beans.factory.ObjectProvider;
import org.springframework.boot.actuate.health.HealthIndicator;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;

@AutoConfiguration
@ConditionalOnClass(HealthIndicator.class)
public class ComponentReadinessAutoConfiguration {
    @Bean
    @ConditionalOnMissingBean
    public ComponentReadinessHealthIndicator componentReadinessHealthIndicator(
            ObjectProvider<ComponentReadiness> componentsProvider) {
        List<ComponentReadiness> components = componentsProvider.orderedStream().toList();
        return new ComponentReadinessHealthIndicator(components);
    }
}
