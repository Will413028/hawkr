package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.grpc.client.AfterSalesGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.CartGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.ProductGrpcClient;
import io.github.will413028.hawkr.order.mq.OrderEventPublisher;
import io.github.will413028.hawkr.order.repository.AutoRefundTaskRepository;
import io.github.will413028.hawkr.order.repository.CartCleanupRetryTaskRepository;
import io.github.will413028.hawkr.order.repository.FinancialLogRepository;
import io.github.will413028.hawkr.order.repository.OrderItemRepository;
import io.github.will413028.hawkr.order.repository.OrderOutboxMapper;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.micrometer.core.instrument.simple.SimpleMeterRegistry;
import io.github.will413028.hawkr.order.repository.RefundRequestRepository;
import io.github.will413028.hawkr.order.repository.StockTxRecordRepository;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

final class OrderServiceTestHarness {
    private OrderServiceTestHarness() {
    }

    static OrderService withCouponRelease(OrderRepository orderRepository, CouponReleaseService couponReleaseService) {
        return new OrderService(
                orderRepository,
                mock(OrderItemRepository.class),
                mock(RefundRequestRepository.class),
                mock(FinancialLogRepository.class),
                mock(StockTxRecordRepository.class),
                mock(CartCleanupRetryTaskRepository.class),
                mock(AutoRefundTaskRepository.class),
                mock(OrderNoGenerator.class),
                mock(ProductGrpcClient.class),
                mock(CartGrpcClient.class),
                mock(OrderConfig.class),
                mock(OrderEventPublisher.class),
                mock(SellerGrpcClient.class),
                mock(BuyerGrpcClient.class),
                mock(AfterSalesGrpcClient.class),
                mock(OrderCompletionTxHandler.class),
                mock(OrderCreationTxHandler.class),
                mock(OrderOutboxMapper.class),
                new io.github.will413028.hawkr.order.checkout.OrderPolicyResolver(),
                couponReleaseService,
                new SimpleMeterRegistry()
        );
    }

    static OrderService withOrderRepository(OrderRepository orderRepository) {
        return withOrderRepository(orderRepository, mock(AfterSalesGrpcClient.class));
    }

    static OrderService withOrderRepository(OrderRepository orderRepository,
                                            AfterSalesGrpcClient afterSalesGrpcClient) {
        return new OrderService(
                orderRepository,
                mock(OrderItemRepository.class),
                mock(RefundRequestRepository.class),
                mock(FinancialLogRepository.class),
                mock(StockTxRecordRepository.class),
                mock(CartCleanupRetryTaskRepository.class),
                mock(AutoRefundTaskRepository.class),
                mock(OrderNoGenerator.class),
                mock(ProductGrpcClient.class),
                mock(CartGrpcClient.class),
                mock(OrderConfig.class),
                mock(OrderEventPublisher.class),
                mock(SellerGrpcClient.class),
                mock(BuyerGrpcClient.class),
                afterSalesGrpcClient,
                mock(OrderCompletionTxHandler.class),
                mock(OrderCreationTxHandler.class),
                mock(OrderOutboxMapper.class),
                new io.github.will413028.hawkr.order.checkout.OrderPolicyResolver(),
                mock(io.github.will413028.hawkr.order.service.CouponReleaseService.class),
                new SimpleMeterRegistry()
        );
    }

    static OrderService withCollaborators(
            OrderRepository orderRepository,
            StockTxRecordRepository stockTxRecordRepository,
            SellerGrpcClient sellerGrpcClient,
            OrderEventPublisher eventPublisher
    ) {
        return withCollaborators(orderRepository, stockTxRecordRepository, sellerGrpcClient,
                mock(BuyerGrpcClient.class), eventPublisher);
    }

    static OrderService withCollaborators(
            OrderRepository orderRepository,
            StockTxRecordRepository stockTxRecordRepository,
            SellerGrpcClient sellerGrpcClient,
            BuyerGrpcClient buyerGrpcClient,
            OrderEventPublisher eventPublisher
    ) {
        return withCollaborators(orderRepository, stockTxRecordRepository, sellerGrpcClient,
                buyerGrpcClient, eventPublisher, mock(OrderOutboxMapper.class));
    }

    static OrderService withCollaborators(
            OrderRepository orderRepository,
            StockTxRecordRepository stockTxRecordRepository,
            SellerGrpcClient sellerGrpcClient,
            BuyerGrpcClient buyerGrpcClient,
            OrderEventPublisher eventPublisher,
            OrderOutboxMapper orderOutboxMapper
    ) {
        OrderCompletionTxHandler orderCompletionTxHandler = mock(OrderCompletionTxHandler.class);
        when(orderCompletionTxHandler.completeOrderInTx(any(), any(), any())).thenReturn(true);

        return new OrderService(
                orderRepository,
                mock(OrderItemRepository.class),
                mock(RefundRequestRepository.class),
                mock(FinancialLogRepository.class),
                stockTxRecordRepository,
                mock(CartCleanupRetryTaskRepository.class),
                mock(AutoRefundTaskRepository.class),
                mock(OrderNoGenerator.class),
                mock(ProductGrpcClient.class),
                mock(CartGrpcClient.class),
                mock(OrderConfig.class),
                eventPublisher,
                sellerGrpcClient,
                buyerGrpcClient,
                mock(AfterSalesGrpcClient.class),
                orderCompletionTxHandler,
                mock(OrderCreationTxHandler.class),
                orderOutboxMapper,
                new io.github.will413028.hawkr.order.checkout.OrderPolicyResolver(),
                mock(io.github.will413028.hawkr.order.service.CouponReleaseService.class),
                new SimpleMeterRegistry()
        );
    }
}
