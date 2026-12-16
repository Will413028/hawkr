package io.github.will413028.hawkr.common.db;

import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.PropertySource;
import org.springframework.core.env.Environment;

@AutoConfiguration(before = DataSourceAutoConfiguration.class)
@EnableConfigurationProperties(DatabaseBootstrapProperties.class)
@PropertySource("classpath:common-core-defaults.properties")
@ConditionalOnProperty(prefix = "hawkr.db.bootstrap", name = "enabled", havingValue = "true", matchIfMissing = true)
public class DatabaseBootstrapAutoConfiguration {
    @Bean
    public static DatabaseBootstrapInitializer databaseBootstrapInitializer(Environment environment) {
        return new DatabaseBootstrapInitializer(environment);
    }
}
