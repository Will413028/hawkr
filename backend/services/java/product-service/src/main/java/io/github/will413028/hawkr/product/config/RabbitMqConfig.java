package io.github.will413028.hawkr.product.config;

import io.github.will413028.hawkr.common.mq.MqConstants;
import org.springframework.amqp.core.*;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class RabbitMqConfig {
    @Bean
    public TopicExchange orderExchange() {
        TopicExchange exchange = new TopicExchange(MqConstants.EXCHANGE_ORDER, true, false);
        exchange.setShouldDeclare(false);
        return exchange;
    }

    @Bean
    public TopicExchange productDlxExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_PRODUCT_DLX, true, false);
    }

    @Bean
    public TopicExchange productExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_PRODUCT, true, false);
    }

    @Bean
    public Queue productOrderCancelledQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_ORDER_CANCELLED)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_ORDER_CANCELLED_DLQ)
                .build();
    }

    @Bean
    public Queue productOrderCancelledDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_ORDER_CANCELLED_DLQ).build();
    }

    @Bean
    public Binding bindOrderCancelled(Queue productOrderCancelledQueue, TopicExchange orderExchange) {
        return BindingBuilder.bind(productOrderCancelledQueue)
                .to(orderExchange)
                .with(MqConstants.ROUTING_KEY_ORDER_CANCELLED);
    }

    @Bean
    public Binding bindProductOrderCancelledDlq(Queue productOrderCancelledDlq, TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productOrderCancelledDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_ORDER_CANCELLED_DLQ);
    }

    @Bean
    public Queue productOrderSalesAccumulatedQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_ORDER_SALES_ACCUMULATED)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_ORDER_SALES_ACCUMULATED_DLQ)
                .build();
    }

    @Bean
    public Queue productOrderSalesAccumulatedDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_ORDER_SALES_ACCUMULATED_DLQ).build();
    }

    @Bean
    public Binding bindOrderSalesAccumulated(Queue productOrderSalesAccumulatedQueue, TopicExchange orderExchange) {
        return BindingBuilder.bind(productOrderSalesAccumulatedQueue)
                .to(orderExchange)
                .with(MqConstants.ROUTING_KEY_ORDER_SALES_ACCUMULATED);
    }

    @Bean
    public Binding bindProductOrderSalesAccumulatedDlq(Queue productOrderSalesAccumulatedDlq, TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productOrderSalesAccumulatedDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_ORDER_SALES_ACCUMULATED_DLQ);
    }

    @Bean
    public TopicExchange buyerExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_BUYER, true, false);
    }

    @Bean
    public Queue productBuyerFavoriteAddedQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_ADDED)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_ADDED_DLQ)
                .build();
    }

    @Bean
    public Queue productBuyerFavoriteAddedDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_ADDED_DLQ).build();
    }

    @Bean
    public Binding bindBuyerFavoriteAdded(Queue productBuyerFavoriteAddedQueue, TopicExchange buyerExchange) {
        return BindingBuilder.bind(productBuyerFavoriteAddedQueue)
                .to(buyerExchange)
                .with(MqConstants.ROUTING_KEY_BUYER_FAVORITE_ADDED);
    }

    @Bean
    public Binding bindProductBuyerFavoriteAddedDlq(Queue productBuyerFavoriteAddedDlq, TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productBuyerFavoriteAddedDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_ADDED_DLQ);
    }

    @Bean
    public Queue productBuyerFavoriteRemovedQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_REMOVED)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_REMOVED_DLQ)
                .build();
    }

    @Bean
    public Queue productBuyerFavoriteRemovedDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_REMOVED_DLQ).build();
    }

    @Bean
    public Binding bindBuyerFavoriteRemoved(Queue productBuyerFavoriteRemovedQueue, TopicExchange buyerExchange) {
        return BindingBuilder.bind(productBuyerFavoriteRemovedQueue)
                .to(buyerExchange)
                .with(MqConstants.ROUTING_KEY_BUYER_FAVORITE_REMOVED);
    }

    @Bean
    public Binding bindProductBuyerFavoriteRemovedDlq(Queue productBuyerFavoriteRemovedDlq, TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productBuyerFavoriteRemovedDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_BUYER_FAVORITE_REMOVED_DLQ);
    }

    @Bean
    public TopicExchange sellerExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_SELLER_BIZ, true, false);
    }

    @Bean
    public Queue productSellerDeletedQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_SELLER_DELETED)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_SELLER_DELETED_DLQ)
                .build();
    }

    @Bean
    public Queue productSellerDeletedDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_SELLER_DELETED_DLQ).build();
    }

    @Bean
    public Binding bindSellerDeleted(Queue productSellerDeletedQueue, TopicExchange sellerExchange) {
        return BindingBuilder.bind(productSellerDeletedQueue)
                .to(sellerExchange)
                .with(MqConstants.ROUTING_KEY_SELLER_DELETED);
    }

    @Bean
    public Binding bindProductSellerDeletedDlq(Queue productSellerDeletedDlq, TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productSellerDeletedDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_SELLER_DELETED_DLQ);
    }

    @Bean
    public Queue productSellerExposureChangedQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_SELLER_EXPOSURE_CHANGED)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_SELLER_EXPOSURE_CHANGED_DLQ)
                .build();
    }

    @Bean
    public Queue productSellerExposureChangedDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_SELLER_EXPOSURE_CHANGED_DLQ).build();
    }

    @Bean
    public Binding bindSellerExposureChanged(Queue productSellerExposureChangedQueue, TopicExchange sellerExchange) {
        return BindingBuilder.bind(productSellerExposureChangedQueue)
                .to(sellerExchange)
                .with(MqConstants.ROUTING_KEY_SELLER_EXPOSURE_CHANGED);
    }

    @Bean
    public Binding bindProductSellerExposureChangedDlq(Queue productSellerExposureChangedDlq, TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productSellerExposureChangedDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_SELLER_EXPOSURE_CHANGED_DLQ);
    }

    @Bean
    public TopicExchange reviewExchange() {
        return new TopicExchange(MqConstants.EXCHANGE_REVIEW, true, false);
    }

    @Bean
    public Queue productReviewStatsQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_REVIEW_STATS)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_REVIEW_STATS_DLQ)
                .build();
    }

    @Bean
    public Queue productReviewStatsDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_REVIEW_STATS_DLQ).build();
    }

    @Bean
    public Binding bindProductReviewCreated(Queue productReviewStatsQueue, TopicExchange reviewExchange) {
        return BindingBuilder.bind(productReviewStatsQueue)
                .to(reviewExchange)
                .with(MqConstants.ROUTING_KEY_REVIEW_CREATED);
    }

    @Bean
    public Binding bindProductReviewHidden(Queue productReviewStatsQueue, TopicExchange reviewExchange) {
        return BindingBuilder.bind(productReviewStatsQueue)
                .to(reviewExchange)
                .with(MqConstants.ROUTING_KEY_REVIEW_HIDDEN);
    }

    @Bean
    public Binding bindProductReviewStatsDlq(Queue productReviewStatsDlq, TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productReviewStatsDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_REVIEW_STATS_DLQ);
    }

    @Bean
    public Queue productCertificationVerifyQueue() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_CERTIFICATION_VERIFY)
                .withArgument("x-dead-letter-exchange", MqConstants.EXCHANGE_PRODUCT_DLX)
                .withArgument("x-dead-letter-routing-key", MqConstants.QUEUE_PRODUCT_CERTIFICATION_VERIFY_DLQ)
                .build();
    }

    @Bean
    public Queue productCertificationVerifyDlq() {
        return QueueBuilder.durable(MqConstants.QUEUE_PRODUCT_CERTIFICATION_VERIFY_DLQ).build();
    }

    @Bean
    public Binding bindProductCertificationVerify(Queue productCertificationVerifyQueue,
                                                  TopicExchange productExchange) {
        return BindingBuilder.bind(productCertificationVerifyQueue)
                .to(productExchange)
                .with(MqConstants.ROUTING_KEY_PRODUCT_CERTIFICATION_VERIFY_REQUESTED);
    }

    @Bean
    public Binding bindProductCertificationVerifyDlq(Queue productCertificationVerifyDlq,
                                                     TopicExchange productDlxExchange) {
        return BindingBuilder.bind(productCertificationVerifyDlq)
                .to(productDlxExchange)
                .with(MqConstants.QUEUE_PRODUCT_CERTIFICATION_VERIFY_DLQ);
    }

}
