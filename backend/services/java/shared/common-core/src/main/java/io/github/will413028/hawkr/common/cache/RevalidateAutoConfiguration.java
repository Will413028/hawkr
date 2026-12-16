package io.github.will413028.hawkr.common.cache;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.PropertySource;

@AutoConfiguration
@EnableConfigurationProperties(WebRevalidateProperties.class)
@PropertySource("classpath:common-core-defaults.properties")
public class RevalidateAutoConfiguration {
    private static final Logger log = LoggerFactory.getLogger(RevalidateAutoConfiguration.class);

    @Bean
    @ConditionalOnMissingBean(RevalidateClient.class)
    public RevalidateClient revalidateClient(WebRevalidateProperties properties) {
        if (!properties.isEnabled()) {
            log.warn("RevalidateClient.disabled hawkr.web-revalidate.base-url / secret 未設定，前端快取將不失效");
        }
        return new RevalidateClient(properties);
    }
}
