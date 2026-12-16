package io.github.will413028.hawkr.aftersales.mq;

import io.github.will413028.hawkr.common.mq.MqConstants;
import org.springframework.amqp.core.Binding;
import org.springframework.amqp.core.BindingBuilder;
import org.springframework.amqp.core.Queue;
import org.springframework.amqp.core.QueueBuilder;
import org.springframework.amqp.core.TopicExchange;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class AfterSalesEventMqConfig {

    @Bean
    public TopicExchange aftersalesExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_AFTERSALES, true, false);
    }

    @Bean
    public TopicExchange aftersalesDlxExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_AFTERSALES_DLX, true, false);
    }

    @Bean
    public TopicExchange sellerWorkspaceExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_SELLER_WORKSPACE, true, false);
    }

    @Bean
    public Queue aftersalesDlq() {
        return QueueBuilder.durable("aftersales.events.dlq").build();
    }

    @Bean
    public Binding dlqBinding(Queue aftersalesDlq, TopicExchange aftersalesDlxExchange) {
        return BindingBuilder.bind(aftersalesDlq).to(aftersalesDlxExchange).with("dlq");
    }
}
