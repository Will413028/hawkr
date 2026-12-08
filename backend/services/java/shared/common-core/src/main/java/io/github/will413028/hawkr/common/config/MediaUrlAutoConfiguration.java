package io.github.will413028.hawkr.common.config;

import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.PropertySource;

@AutoConfiguration
@EnableConfigurationProperties(MediaUrlProperties.class)
@PropertySource("classpath:common-core-defaults.properties")
public class MediaUrlAutoConfiguration {
}
