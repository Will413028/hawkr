package io.github.will413028.hawkr.cart.config;

import io.github.will413028.hawkr.common.mq.MqConstants;
import org.springframework.amqp.core.Binding;
import org.springframework.amqp.core.BindingBuilder;
import org.springframework.amqp.core.Queue;
import org.springframework.amqp.core.QueueBuilder;
import org.springframework.amqp.core.TopicExchange;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class RabbitMqConfig {
    @Bean
    public TopicExchange cartSellerExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_SELLER_BIZ, true, false);
    }

    @Bean
    public TopicExchange cartDlxExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_CART_DLX, true, false);
    }

    @Bean
    public Queue cartSellerProfileChangedQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_CART_SELLER_PROFILE_CHANGED)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_CART_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_CART_SELLER_PROFILE_CHANGED_DLQ)
                .build();
    }

    @Bean
    public Queue cartSellerProfileChangedDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_CART_SELLER_PROFILE_CHANGED_DLQ).build();
    }

    @Bean
    public Binding bindCartSellerProfileChanged(Queue cartSellerProfileChangedQueue, TopicExchange cartSellerExchange) {
        return BindingBuilder.bind(cartSellerProfileChangedQueue)
                .to(cartSellerExchange)
                .with(MqConstants.ROUTING_KEY_SELLER_PROFILE_CHANGED);
    }

    @Bean
    public Binding bindCartSellerProfileChangedDlq(Queue cartSellerProfileChangedDlq, TopicExchange cartDlxExchange) {
        return BindingBuilder.bind(cartSellerProfileChangedDlq)
                .to(cartDlxExchange)
                .with(MqConstants.QUEUE_CART_SELLER_PROFILE_CHANGED_DLQ);
    }
}
