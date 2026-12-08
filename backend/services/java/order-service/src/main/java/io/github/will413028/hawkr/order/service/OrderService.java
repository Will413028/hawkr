package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.CommerceModel;
import io.github.will413028.hawkr.common.utils.code.CollectionModel;
import io.github.will413028.hawkr.common.utils.code.FulfillmentMode;
import io.github.will413028.hawkr.common.utils.code.InvoiceModel;
import io.github.will413028.hawkr.common.utils.code.StockOperationStatus;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.order.util.ColumnWidth;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.mq.MqConstants;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.OrderEventType;
import io.github.will413028.hawkr.common.utils.code.OrderItemStatus;
import io.github.will413028.hawkr.common.utils.code.OrderStatus;
import io.github.will413028.hawkr.common.utils.code.OutboxEventStatus;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.config.OrderConfig;
import io.github.will413028.hawkr.order.entity.*;
import io.github.will413028.hawkr.order.exception.InsufficientStockException;
import io.github.will413028.hawkr.order.exception.InvalidStatusException;
import io.github.will413028.hawkr.order.exception.OrderNotFoundException;
import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.AfterSalesGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.CartGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.ProductGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.SellerCaseClassification;
import io.github.will413028.hawkr.order.mq.OrderEventPublisher;
import io.github.will413028.hawkr.order.mq.dto.OrderCancelledPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderCompletedPayload;
import io.github.will413028.hawkr.order.mq.dto.OrderReceiptConfirmedPayload;
import io.github.will413028.hawkr.order.repository.*;
import io.github.will413028.hawkr.product.grpc.StockItem;
import io.github.will413028.hawkr.product.grpc.StockOperationResponse;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import io.micrometer.core.instrument.Counter;
import io.micrometer.core.instrument.MeterRegistry;
import io.github.will413028.hawkr.order.checkout.OrderPolicyResolver;
import io.github.will413028.hawkr.order.checkout.OrderPolicySnapshot;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.UUID;

@Service
public class OrderService {
    private static final ObsLogger log = ObsLogger.forClass(OrderService.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final OrderRepository orderRepository;
    private final OrderItemRepository orderItemRepository;
    private final RefundRequestRepository refundRequestRepository;
    private final FinancialLogRepository financialLogRepository;
    private final StockTxRecordRepository stockTxRecordRepository;
    private final CartCleanupRetryTaskRepository cartCleanupRetryTaskRepository;
    private final AutoRefundTaskRepository autoRefundTaskRepository;
    private final OrderNoGenerator orderNoGenerator;
    private final ProductGrpcClient productGrpcClient;
    private final CartGrpcClient cartGrpcClient;
    private final OrderConfig orderConfig;
    private final OrderEventPublisher eventPublisher;
    private final SellerGrpcClient sellerGrpcClient;
    private final BuyerGrpcClient buyerGrpcClient;
    private final AfterSalesGrpcClient afterSalesGrpcClient;
    private final OrderCompletionTxHandler orderCompletionTxHandler;
    private final OrderCreationTxHandler orderCreationTxHandler;
    private final OrderOutboxMapper orderOutboxMapper;
    private final io.github.will413028.hawkr.order.checkout.OrderPolicyResolver orderPolicyResolver;
    private final Counter ordersCreatedCounter;
    private final CouponReleaseService couponReleaseService;

    public OrderService(
            OrderRepository orderRepository,
            OrderItemRepository orderItemRepository,
            RefundRequestRepository refundRequestRepository,
            FinancialLogRepository financialLogRepository,
            StockTxRecordRepository stockTxRecordRepository,
            CartCleanupRetryTaskRepository cartCleanupRetryTaskRepository,
            AutoRefundTaskRepository autoRefundTaskRepository,
            OrderNoGenerator orderNoGenerator,
            ProductGrpcClient productGrpcClient,
            CartGrpcClient cartGrpcClient,
            OrderConfig orderConfig,
            OrderEventPublisher eventPublisher,
            SellerGrpcClient sellerGrpcClient,
            BuyerGrpcClient buyerGrpcClient,
            AfterSalesGrpcClient afterSalesGrpcClient,
            OrderCompletionTxHandler orderCompletionTxHandler,
            OrderCreationTxHandler orderCreationTxHandler,
            OrderOutboxMapper orderOutboxMapper,
            io.github.will413028.hawkr.order.checkout.OrderPolicyResolver orderPolicyResolver,
            CouponReleaseService couponReleaseService,
            MeterRegistry meterRegistry
    ) {
        this.couponReleaseService = couponReleaseService;
        this.orderRepository = orderRepository;
        this.orderItemRepository = orderItemRepository;
        this.refundRequestRepository = refundRequestRepository;
        this.financialLogRepository = financialLogRepository;
        this.stockTxRecordRepository = stockTxRecordRepository;
        this.cartCleanupRetryTaskRepository = cartCleanupRetryTaskRepository;
        this.autoRefundTaskRepository = autoRefundTaskRepository;
        this.orderNoGenerator = orderNoGenerator;
        this.productGrpcClient = productGrpcClient;
        this.cartGrpcClient = cartGrpcClient;
        this.orderConfig = orderConfig;
        this.eventPublisher = eventPublisher;
        this.sellerGrpcClient = sellerGrpcClient;
        this.buyerGrpcClient = buyerGrpcClient;
        this.afterSalesGrpcClient = afterSalesGrpcClient;
        this.orderCompletionTxHandler = orderCompletionTxHandler;
        this.orderCreationTxHandler = orderCreationTxHandler;
        this.orderOutboxMapper = orderOutboxMapper;
        this.orderPolicyResolver = orderPolicyResolver;
        this.ordersCreatedCounter = Counter.builder("hawkr_orders_created")
                .description("訂單建立成功總數（business health，issue #1369）")
                .register(meterRegistry);
    }

    public String createOrder(
            long buyerId,
            long storeId,
            List<CreateOrderItemParam> items,
            long totalOriginalAmount,
            long totalActualAmount,
            String checkoutId,
            String deliveryTemp
    ) {
        items = new ArrayList<>(items);
        items.sort(Comparator.comparing(CreateOrderItemParam::skuId));

        boolean cartLocked = false;
        if (checkoutId != null && !checkoutId.isEmpty()) {
            List<String> skuIds = items.stream()
                    .map(i -> String.valueOf(i.skuId()))
                    .toList();
            int lockResult = cartGrpcClient.checkoutLock(buyerId, checkoutId, skuIds);
            if (lockResult != 0) {
                throwLockFailureWithOrderAlreadyCreatedCheck(buyerId, items);
            }
            cartLocked = true;
        }

        try {
            String stockTxId = UUID.randomUUID().toString();

            List<StockItem> stockItems = items.stream()
                    .map(i -> StockItem.newBuilder().setSkuId(String.valueOf(i.skuId())).setQuantity(String.valueOf(i.quantity())).build())
                    .toList();

            String payloadJson = serializePayload(items);
            StockTxRecordEntity initRecord = new StockTxRecordEntity();
            initRecord.setStockTxId(stockTxId);
            initRecord.setPhase(OrderConstants.STOCK_TX_PHASE_DEDUCT);
            initRecord.setStatus(OrderConstants.STOCK_TX_STATUS_INIT);
            initRecord.setPayloadSnapshot(payloadJson);
            initRecord.setRetryCount(0);
            stockTxRecordRepository.insert(initRecord);

            StockOperationResponse deductResponse;
            try {
                deductResponse = productGrpcClient.deductStock(stockTxId, stockItems);
            } catch (Exception e) {
                log.error("OrderService.createOrder.deductStock.error", "扣庫存 gRPC 失敗", e);
                stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT, OrderConstants.STOCK_TX_STATUS_FAILED, e.getMessage(), 60);
                throw new OrderBusinessException(GrpcResponseCode.SERVICE_UNAVAILABLE, "庫存服務不可用，請稍後重試");
            }

            StockOperationStatus deductOpStatus;
            try {
                deductOpStatus = StockOperationStatus.fromValue(deductResponse.getStatus());
            } catch (IllegalArgumentException e) {
                stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT, OrderConstants.STOCK_TX_STATUS_FAILED,
                        deductResponse.getStatus() + ": " + deductResponse.getMessage(), 60);
                throw new OrderBusinessException(GrpcResponseCode.INTERNAL_ERROR, "庫存扣減失敗（未知 status）: " + deductResponse.getStatus());
            }
            switch (deductOpStatus) {
                case SUCCESS, ALREADY_APPLIED -> {
                }
                case INSUFFICIENT_STOCK -> {
                    stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT, OrderConstants.STOCK_TX_STATUS_FAILED, "庫存不足", 0);
                    List<InsufficientStockException.Item> insufficientItems = deductResponse.getInsufficientItemsList().stream()
                            .map(item -> new InsufficientStockException.Item(
                                    item.getSkuId(), item.getRequestedQty(), item.getAvailableQty()))
                            .toList();
                    throw new InsufficientStockException(deductResponse.getMessage(), insufficientItems);
                }
                default -> {
                    stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT, OrderConstants.STOCK_TX_STATUS_FAILED,
                            deductResponse.getStatus() + ": " + deductResponse.getMessage(), 60);
                    throw new OrderBusinessException(GrpcResponseCode.INTERNAL_ERROR, "庫存扣減失敗: " + deductResponse.getMessage());
                }
            }

            String orderNo;
            try {
                orderNo = orderCreationTxHandler.createOrderInTx(buyerId, storeId, items,
                        totalOriginalAmount, totalActualAmount, stockTxId, checkoutId, deliveryTemp,
                        orderPolicyResolver.resolve());
            } catch (Exception e) {
                log.error("OrderService.createOrder.dbTx.error", "建單 DB 交易失敗，執行庫存補償", e);
                compensateStock(stockTxId, stockItems);
                throw e;
            }

            log.info("OrderService.createOrder.success", "建立訂單成功", "orderNo", orderNo);
            ordersCreatedCounter.increment();

            if (checkoutId != null && !checkoutId.isEmpty()) {
                cleanupCartAfterOrderCreation(buyerId, checkoutId, orderNo);
            }

            return orderNo;
        } catch (Exception e) {
            if (cartLocked) {
                cartGrpcClient.checkoutUnlock(buyerId, checkoutId);
            }
            throw e;
        }
    }

    private static final String RFQ_LANE_PLATFORM = "PLATFORM";
    private static final String RFQ_LANE_EXTERNAL = "EXTERNAL";

    public record RfqOrderResult(String orderNo, java.time.LocalDateTime paymentDeadline, boolean replayed) {
    }

    public RfqOrderResult createRfqOrder(
            long buyerId, long storeId, long acceptanceId,
            long totalAmount, long shippingFee,
            UUID skuId, String skuName, long unitPrice,
            String deliveryTemp, String lane
    ) {
        OrderEntity existing = orderRepository.findByAcceptanceId(acceptanceId);
        if (existing != null) {
            return new RfqOrderResult(existing.getOrderNo(), existing.getPaymentDeadline(), true);
        }

        if (!RFQ_LANE_PLATFORM.equals(lane) && !RFQ_LANE_EXTERNAL.equals(lane)) {
            throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
        }

        OrderPolicySnapshot policySnapshot = new OrderPolicySnapshot(
                CommerceModel.SELLER_DIRECT.value(),
                CollectionModel.SELLER_MERCHANT.value(),
                FulfillmentMode.SELLER_MANAGED.value(),
                InvoiceModel.SELLER_TO_BUYER.value(),
                OrderPolicyResolver.POLICY_VERSION);

        if (!sellerGrpcClient.getSellerMeta(storeId).getCanAcceptOrders()) {
            throw new OrderBusinessException(GrpcResponseCode.SELLER_NOT_ONBOARDED);
        }
        String merId = "";

        List<CreateOrderItemParam> items = List.of(new CreateOrderItemParam(
                skuId, skuName, 1, unitPrice, unitPrice, 0L, "", null, null));

        try {
            OrderEntity created = orderCreationTxHandler.createRfqOrderInTx(
                    buyerId, storeId, acceptanceId, items,
                    totalAmount, shippingFee,
                    deliveryTemp,
                    merId,
                    policySnapshot);
            log.info("OrderService.createRfqOrder.success",
                    "RFQ 建單成功 acceptanceId=" + acceptanceId, "orderNo", created.getOrderNo());
            ordersCreatedCounter.increment();
            return new RfqOrderResult(created.getOrderNo(), created.getPaymentDeadline(), false);
        } catch (DuplicateKeyException e) {
            OrderEntity raced = orderRepository.findByAcceptanceId(acceptanceId);
            if (raced != null) {
                return new RfqOrderResult(raced.getOrderNo(), raced.getPaymentDeadline(), true);
            }
            throw e;
        }
    }

    private void compensateStock(String stockTxId, List<StockItem> stockItems) {
        try {
            StockOperationResponse response = productGrpcClient.restoreStock(stockTxId, stockItems);
            if (StockOperationStatus.SUCCESS.value().equals(response.getStatus())
                    || StockOperationStatus.ALREADY_APPLIED.value().equals(response.getStatus())
                    || StockOperationStatus.NOOP_NOT_FOUND.value().equals(response.getStatus())) {
                stockTxRecordRepository.insertRestoreIfAbsent(stockTxId, null,
                        OrderConstants.STOCK_TX_PHASE_RESTORE, OrderConstants.STOCK_TX_STATUS_SUCCESS, "{}");
            } else {
                log.error("OrderService.compensateStock.failed", "庫存補償回傳非成功狀態: " + response.getStatus());
                writeFailedRestoreRecord(stockTxId, "回傳狀態: " + response.getStatus());
            }
        } catch (Exception e) {
            log.error("OrderService.compensateStock.error", "庫存補償 gRPC 失敗", e);
            writeFailedRestoreRecord(stockTxId, e.getMessage());
        }
    }

    private void writeFailedRestoreRecord(String stockTxId, String error) {
        if (stockTxRecordRepository.findByStockTxIdAndPhase(
                stockTxId, OrderConstants.STOCK_TX_PHASE_RESTORE) != null) {
            return;
        }
        StockTxRecordEntity restoreRecord = new StockTxRecordEntity();
        restoreRecord.setStockTxId(stockTxId);
        restoreRecord.setPhase(OrderConstants.STOCK_TX_PHASE_RESTORE);
        restoreRecord.setStatus(OrderConstants.STOCK_TX_STATUS_FAILED);
        restoreRecord.setPayloadSnapshot("{}");
        restoreRecord.setLastError(error);
        restoreRecord.setRetryCount(1);
        restoreRecord.setNextRetryTime(DateTimeUtils.nowUtc().plusSeconds(60));
        stockTxRecordRepository.insert(restoreRecord);
    }

    @Transactional
    public void cancelOrder(long buyerId, String orderNo) {
        OrderEntity order = orderRepository.findByOrderNoForUpdate(orderNo);
        if (order == null) {
            throw new OrderNotFoundException(orderNo);
        }
        if (order.getBuyerId() != buyerId) {
            throw new OrderNotFoundException(orderNo);
        }
        if (!OrderStatus.PENDING_PAYMENT.value().equals(order.getStatus())) {
            throw new InvalidStatusException("僅待付款訂單可取消");
        }

        int updated = orderRepository.cancelOrderByBuyerCas(orderNo,
                OrderStatus.PENDING_PAYMENT.value(), OrderStatus.CANCELLED.value());
        if (updated == 0) {
            throw new InvalidStatusException("訂單狀態已變更，無法取消");
        }
        insertCancelledOutbox(orderNo);
        enqueueCouponReleaseIfHeld(order);
        eventPublisher.emitSellerOrderUpdated(
                order.getStoreId(), orderNo, OrderEventPublisher.SRC_SYSTEM,
                OrderStatus.PENDING_PAYMENT.value(), OrderStatus.CANCELLED.value());
    }

    @Transactional
    public int cancelOrderInternalInTx(String orderNo, String cancelReason, String cancelRemark, String cancelByRole) {
        int updated = orderRepository.cancelOrderInternalCas(
                orderNo,
                OrderStatus.CANCELLED.value(),
                cancelReason,
                cancelRemark != null ? cancelRemark : "",
                cancelByRole);
        if (updated == 0) {
            return 0;
        }
        insertCancelledOutbox(orderNo);
        enqueueCouponReleaseIfHeld(orderRepository.findByOrderNo(orderNo));
        return updated;
    }

    public void enqueueCouponReleaseIfHeld(OrderEntity order) {
        if (order == null) {
            return;
        }
        String couponInstanceId = order.getCouponInstanceId();
        if (couponInstanceId != null && !couponInstanceId.isEmpty()) {
            couponReleaseService.enqueueInTx(order.getOrderNo(), couponInstanceId);
        }
    }

    public void insertCancelledOutbox(String orderNo) {
        StockTxRecordEntity deductRecord = stockTxRecordRepository.findDeductByOrderNo(orderNo);
        if (deductRecord == null || !OrderConstants.STOCK_TX_STATUS_SUCCESS.equals(deductRecord.getStatus())) {
            return;
        }

        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            log.error("OrderService.insertCancelledOutbox.orderNotFound",
                    "查無訂單，跳過 order.cancelled 落 outbox", "orderNo", orderNo);
            return;
        }

        List<StockItem> stockItems = parsePayloadToStockItems(deductRecord.getPayloadSnapshot());
        List<OrderCancelledPayload.StockItemPayload> items = stockItems.stream()
                .map(si -> new OrderCancelledPayload.StockItemPayload(UUID.fromString(si.getSkuId()), si.getQuantity()))
                .toList();

        OrderCancelledPayload core = new OrderCancelledPayload(
                orderNo,
                deductRecord.getStockTxId(),
                items,
                DateTimeUtils.nowUtc().toString(),
                order.getBuyerId(),
                null,
                order.getStoreId(),
                null,
                null,
                null,
                order.getCancelReason());

        OrderOutboxEntity outbox = new OrderOutboxEntity();
        outbox.setAggregateId(orderNo);
        outbox.setEventType(OrderEventType.ORDER_CANCELLED.value());
        outbox.setExchange(MqConstants.EXCHANGE_ORDER);
        outbox.setRoutingKey(MqConstants.ROUTING_KEY_ORDER_CANCELLED);
        outbox.setStatus(OutboxEventStatus.PENDING.value());
        outbox.setRetryCount(0);
        try {
            outbox.setPayload(MAPPER.writeValueAsString(core));
        } catch (JsonProcessingException e) {
            throw new IllegalStateException("order.cancelled payload 序列化失敗 orderNo=" + orderNo, e);
        }
        orderOutboxMapper.insert(outbox);
    }

    @Deprecated
    public void releaseStockAfterCancel(String orderNo) {
        StockTxRecordEntity deductRecord = stockTxRecordRepository.findDeductByOrderNo(orderNo);
        if (deductRecord == null || !OrderConstants.STOCK_TX_STATUS_SUCCESS.equals(deductRecord.getStatus())) {
            return;
        }

        List<StockItem> items = parsePayloadToStockItems(deductRecord.getPayloadSnapshot());
        compensateStock(deductRecord.getStockTxId(), items);
    }

    public OrderEntity getOrderByNo(String orderNo) {
        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            throw new OrderNotFoundException(orderNo);
        }
        return order;
    }

    public List<OrderItemEntity> getOrderItems(String orderNo) {
        return orderItemRepository.findByOrderNo(orderNo);
    }

    public List<RefundRequestEntity> getRefundHistory(String orderNo) {
        return refundRequestRepository.findByOrderNo(orderNo);
    }

    @Transactional
    public void updateCouponInstanceId(String orderNo, String instanceId) {
        int updated = orderRepository.updateCouponInstanceIdIfAbsent(orderNo, instanceId);
        if (updated == 0) {
            OrderEntity order = orderRepository.findByOrderNo(orderNo);
            if (order == null) {
                throw new OrderNotFoundException(orderNo);
            }
            log.info("OrderService.updateCouponInstanceId.skip",
                    "coupon_instance_id 已存在，跳過寫入；existing="
                            + order.getCouponInstanceId() + ", incoming=" + instanceId,
                    "orderNo", orderNo);
        }
    }

    public List<FinancialLogEntity> getFinancialLogs(String sourceRefNo) {
        return financialLogRepository.findBySourceRefNo(sourceRefNo);
    }

    public List<OrderEntity> getMyOrders(long buyerId, String statusFilter, int page, int size) {
        int offset = (page - 1) * size;
        List<String> statusList = parseStatusFilter(statusFilter);
        return orderRepository.findByUserIdAndStatus(buyerId, statusList, size, offset);
    }

    public long countMyOrders(long buyerId, String statusFilter) {
        List<String> statusList = parseStatusFilter(statusFilter);
        return orderRepository.countByUserIdAndStatus(buyerId, statusList);
    }

    public List<OrderStatusCountResult> getMyOrderStatusCounts(long buyerId) {
        return orderRepository.countMyOrdersGroupByStatus(buyerId);
    }

    public SellerOrderQuery sellerOrderQuery(long storeId, long buyerId, String statusFilter,
                                             String keyword, String dateFrom, String dateTo) {
        return new SellerOrderQuery(storeId, buyerId, parseStatusFilter(statusFilter),
                toKeywordPattern(keyword), parseDateBound(dateFrom, "date_from", false),
                parseDateBound(dateTo, "date_to", true));
    }

    public List<OrderEntity> getSellerOrders(SellerOrderQuery query, int page, int size) {
        int offset = (page - 1) * size;
        return orderRepository.findSellerOrders(query, size, offset);
    }

    public long countSellerOrders(SellerOrderQuery query) {
        return orderRepository.countSellerOrders(query);
    }

    private static String toKeywordPattern(String keyword) {
        if (keyword == null || keyword.isBlank()) {
            return null;
        }
        String escaped = keyword.trim()
                .replace("\\", "\\\\")
                .replace("%", "\\%")
                .replace("_", "\\_");
        return "%" + escaped + "%";
    }

    private static LocalDateTime parseDateBound(String iso, String fieldName, boolean upperBound) {
        if (iso == null || iso.isBlank()) {
            return null;
        }
        LocalDateTime parsed = DateTimeUtils.parseIso8601(iso);
        if (parsed == null) {
            throw new IllegalArgumentException(fieldName + " 格式不合法（需 ISO 8601 UTC）: " + iso);
        }
        boolean dateOnly = iso.trim().length() == 10 && iso.indexOf('T') < 0;
        return upperBound && dateOnly
                ? parsed.toLocalDate().atTime(23, 59, 59, 999_999_000)
                : parsed;
    }

    private List<String> parseStatusFilter(String statusFilter) {
        if (statusFilter == null || statusFilter.isBlank()) {
            return List.of();
        }
        return java.util.Arrays.stream(statusFilter.split(","))
                .map(String::trim)
                .filter(s -> !s.isEmpty())
                .toList();
    }

    public long[] getSellerOrderStatusCounts(long storeId) {
        SellerCaseClassification cls = afterSalesGrpcClient.getSellerCaseClassification(storeId);
        List<String> excludeOrderNos = new ArrayList<>(cls.activeOrderNos());
        excludeOrderNos.addAll(cls.completedOverrideOrderNos());

        long pending = orderRepository.countBySellerStatusExcludingOrders(
                storeId,
                List.of(OrderStatus.PAID.value(), OrderStatus.PENDING_SHIPMENT.value()),
                excludeOrderNos);

        long inProgress = orderRepository.countBySellerStatusExcludingOrders(
                storeId,
                List.of(OrderStatus.IN_TRANSIT.value(), OrderStatus.WAITING_PICKUP.value(),
                        OrderStatus.SHIPPING_ABNORMAL.value(), OrderStatus.DELIVERED.value()),
                excludeOrderNos);

        long closedBase = orderRepository.countBySellerStatusExcludingOrders(
                storeId,
                List.of(OrderStatus.COMPLETED.value(), OrderStatus.PARTIALLY_REFUNDED.value(),
                        OrderStatus.FULLY_REFUNDED.value(), OrderStatus.CANCELLED.value()),
                cls.activeOrderNos());

        long closedOverride = orderRepository.countBySellerOrdersInStatus(
                storeId,
                cls.completedOverrideOrderNos(),
                List.of(OrderStatus.PAID.value(), OrderStatus.PENDING_SHIPMENT.value(),
                        OrderStatus.IN_TRANSIT.value(), OrderStatus.WAITING_PICKUP.value(),
                        OrderStatus.SHIPPING_ABNORMAL.value(), OrderStatus.DELIVERED.value()));

        long closed = closedBase + closedOverride;

        return new long[]{pending, inProgress, closed, cls.activeCaseCount()};
    }

    public static final List<String> QUALIFYING_ORDER_STATUSES = List.of(
            OrderStatus.PAID.value(),
            OrderStatus.PENDING_SHIPMENT.value(),
            OrderStatus.IN_TRANSIT.value(),
            OrderStatus.WAITING_PICKUP.value(),
            OrderStatus.SHIPPING_ABNORMAL.value(),
            OrderStatus.DELIVERED.value(),
            OrderStatus.COMPLETED.value(),
            OrderStatus.PARTIALLY_REFUNDED.value());

    public List<SellerRevenueResult> getTopSellersByRevenue(int days, int limit) {
        if (days <= 0) days = 30;
        if (limit <= 0) limit = 10;
        if (limit > 50) limit = 50;
        return orderRepository.findTopSellersByRevenue(days, limit, QUALIFYING_ORDER_STATUSES);
    }

    public record StoreOrderStatsPage(List<StoreOrderStatsResult> rows, long nextAfterStoreId) {}

    public StoreOrderStatsPage listStoreOrderStats(int days, long afterStoreId, int pageSize) {
        List<StoreOrderStatsResult> fetched = orderRepository.findStoreOrderStats(
                days, afterStoreId, pageSize + 1, QUALIFYING_ORDER_STATUSES,
                OrderStatus.CANCELLED.value(), "SELLER");
        if (fetched.size() <= pageSize) {
            return new StoreOrderStatsPage(fetched, 0L);
        }
        List<StoreOrderStatsResult> rows = fetched.subList(0, pageSize);
        return new StoreOrderStatsPage(rows, rows.get(pageSize - 1).getStoreId());
    }

    public List<StorePeriodOrderStatsResult> getStorePeriodOrderStats(long storeId, List<long[]> windows) {
        List<StorePeriodOrderStatsResult> out = new ArrayList<>(windows.size());
        for (long[] w : windows) {
            out.add(orderRepository.findStorePeriodOrderStats(storeId, w[0], w[1], QUALIFYING_ORDER_STATUSES));
        }
        return out;
    }

    public List<OrderEntity> searchOrders(String orderNo, long buyerId, long storeId, String status, int page, int size) {
        int offset = (page - 1) * size;
        return orderRepository.searchOrders(orderNo != null ? orderNo : "", buyerId, storeId, status, size, offset);
    }

    public long countSearchOrders(String orderNo, long buyerId, long storeId, String status) {
        return orderRepository.countSearchOrders(orderNo != null ? orderNo : "", buyerId, storeId, status);
    }

    public OrderEntity getOrderForShipping(String orderNo) {
        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            throw new OrderNotFoundException(orderNo);
        }
        return order;
    }

    public boolean completeOrder(String orderNo, String confirmType) {
        return completeOrder(orderNo, confirmType, null);
    }

    public boolean completeOrder(String orderNo, String confirmType, String receiptPhotoKeysJson) {
        return orderCompletionTxHandler.completeOrderInTx(orderNo, confirmType, receiptPhotoKeysJson);
    }

    public void confirmReceipt(long buyerId, String orderNo) {
        confirmReceipt(buyerId, orderNo, null);
    }

    public void confirmReceipt(long buyerId, String orderNo, String receiptPhotoKeysJson) {
        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            throw new OrderNotFoundException(orderNo);
        }
        if (order.getBuyerId() != buyerId) {
            throw new OrderNotFoundException(orderNo);
        }
        if (!OrderStatus.DELIVERED.value().equals(order.getStatus())) {
            if (OrderStatus.COMPLETED.value().equals(order.getStatus())) {
                log.info("OrderService.confirmReceipt.idempotent", "訂單已完成，跳過", "orderNo", orderNo);
                return;
            }
            throw new InvalidStatusException("僅已送達訂單可確認收貨，當前狀態: " + order.getStatus());
        }

        AfterSalesGrpcClient.ConfirmReceiptCaseResult caseResult =
                afterSalesGrpcClient.cancelActiveCaseOnConfirmReceipt(orderNo, buyerId);
        if (caseResult.outcome() == AfterSalesGrpcClient.ConfirmReceiptOutcome.BLOCKED) {
            log.info("OrderService.confirmReceipt.blockedByAftersale",
                    "訂單有進行中售後 case，擋住確認收貨, caseNo=" + caseResult.caseNo()
                            + ", blockingStatus=" + caseResult.blockingStatus(),
                    "orderNo", orderNo);
            throw new OrderBusinessException(GrpcResponseCode.AFTERSALE_CONFIRM_RECEIPT_BLOCKED);
        }

        completeOrder(orderNo, OrderConstants.CONFIRM_TYPE_MANUAL, receiptPhotoKeysJson);
    }

    private void cleanupCartAfterOrderCreation(long buyerId, String checkoutId, String orderNo) {
        cartGrpcClient.removeItemsByCheckoutId(buyerId, checkoutId);

        try {
            CartCleanupRetryTaskEntity task = new CartCleanupRetryTaskEntity();
            task.setTaskId(TsidUtil.generate());
            task.setOrderNo(orderNo);
            task.setCheckoutId(checkoutId);
            task.setBuyerId(buyerId);
            task.setStatus(OrderConstants.TASK_STATUS_PENDING);
            task.setRetryCount(0);
            task.setMaxRetryCount(OrderConstants.DEFAULT_MAX_RETRY_COUNT);
            task.setNextRetryTime(DateTimeUtils.nowUtc());
            cartCleanupRetryTaskRepository.insert(task);
        } catch (Exception e) {
            log.error("OrderService.cleanupCart.taskFailed", "建立購物車清理重試任務失敗", e);
        }
    }

    public void unlockCartForOrder(String orderNo) {
        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            return;
        }
        String checkoutId = order.getCheckoutId();
        if (checkoutId != null && !checkoutId.isEmpty()) {
            cartGrpcClient.checkoutUnlock(order.getBuyerId(), checkoutId);
        }
    }

    public void removeCartItemsForOrder(String orderNo) {
        OrderEntity order = orderRepository.findByOrderNo(orderNo);
        if (order == null) {
            return;
        }
        String checkoutId = order.getCheckoutId();
        if (checkoutId != null && !checkoutId.isEmpty()) {
            cartGrpcClient.removeItemsByCheckoutId(order.getBuyerId(), checkoutId);
        }
    }

    private void throwLockFailureWithOrderAlreadyCreatedCheck(long buyerId, List<CreateOrderItemParam> items) {
        List<UUID> skuIds = items.stream()
                .map(CreateOrderItemParam::skuId)
                .toList();
        OrderEntity existing = orderRepository.findLatestPendingPaymentByBuyerAndSkus(buyerId, skuIds);
        if (existing != null) {
            log.info("OrderService.checkoutLock.alreadyCreated",
                    "鎖定失敗但 buyer 已有 PENDING_PAYMENT 訂單，回 ORDER_ALREADY_CREATED",
                    "orderNo", existing.getOrderNo());
            throw new OrderBusinessException(GrpcResponseCode.ORDER_ALREADY_CREATED, existing.getOrderNo());
        }
        log.warn("OrderService.checkoutLock.failed",
                "鎖定失敗且查無對應 PENDING_PAYMENT 訂單，可能為真併發或殘留 LOCKED buyerId=" + buyerId);
        throw new OrderBusinessException(GrpcResponseCode.CHECKOUT_LOCK_FAILED);
    }

    private String serializePayload(List<CreateOrderItemParam> items) {
        try {
            List<PayloadItem> payloadItems = items.stream()
                    .map(i -> new PayloadItem(i.skuId(), i.quantity()))
                    .toList();
            return MAPPER.writeValueAsString(payloadItems);
        } catch (JsonProcessingException e) {
            throw new OrderBusinessException(GrpcResponseCode.INTERNAL_ERROR, "序列化 payload 失敗");
        }
    }

    private List<StockItem> parsePayloadToStockItems(String json) {
        try {
            PayloadItem[] payloadItems = MAPPER.readValue(json, PayloadItem[].class);
            return java.util.Arrays.stream(payloadItems)
                    .map(p -> StockItem.newBuilder().setSkuId(String.valueOf(p.skuId())).setQuantity(String.valueOf(p.quantity())).build())
                    .toList();
        } catch (JsonProcessingException e) {
            throw new OrderBusinessException(GrpcResponseCode.INTERNAL_ERROR, "解析 payload 失敗");
        }
    }

    public String createOrderFromCheckout(CreateOrderParams params) {
        if (params.checkoutId() != null && !params.checkoutId().isEmpty()) {
            OrderEntity existing = orderRepository.findByCheckoutId(params.checkoutId());
            if (existing != null) {
                log.info("OrderService.createOrderFromCheckout.idempotent", "冪等命中，返回既有訂單",
                        "orderNo", existing.getOrderNo());
                return existing.getOrderNo();
            }
        }

        return createOrder(
                params.buyerId(), params.storeId(), params.items(),
                params.totalOriginalAmount(), params.totalActualAmount(),
                params.checkoutId(), params.deliveryTemp(),
                params.shippingFee(),
                params.recipientName(), params.recipientPhone(),
                params.shippingAddress(), params.shippingNote(),
                params.orderRemark(),
                params.merId(), params.discountAmount(),
                params.invoiceSnapshot(), params.policySnapshot()
        );
    }

    public String createOrder(
            long buyerId, long storeId,
            List<CreateOrderItemParam> items,
            long totalOriginalAmount, long totalActualAmount,
            String checkoutId, String deliveryTemp,
            long shippingFee,
            String recipientName, String recipientPhone,
            String shippingAddress, String shippingNote,
            String orderRemark,
            String merId, long discountAmount,
            io.github.will413028.hawkr.order.checkout.InvoiceIntakeResolver.Snapshot invoiceSnapshot,
            io.github.will413028.hawkr.order.checkout.OrderPolicySnapshot policySnapshot
    ) {
        if (recipientName != null) {
            ColumnWidth.requireWithin(recipientName, ColumnWidth.RECIPIENT_NAME, "收件人姓名");
        }
        if (shippingAddress != null) {
            ColumnWidth.requireWithin(shippingAddress, ColumnWidth.SHIPPING_ADDRESS, "收件地址");
        }

        items = new ArrayList<>(items);
        items.sort(Comparator.comparing(CreateOrderItemParam::skuId));

        boolean cartLocked = false;
        if (checkoutId != null && !checkoutId.isEmpty()) {
            List<String> skuIds = items.stream()
                    .map(i -> String.valueOf(i.skuId()))
                    .toList();
            int lockResult = cartGrpcClient.checkoutLock(buyerId, checkoutId, skuIds);
            if (lockResult != 0) {
                throwLockFailureWithOrderAlreadyCreatedCheck(buyerId, items);
            }
            cartLocked = true;
        }

        try {
            String stockTxId = UUID.randomUUID().toString();
            List<StockItem> stockItems = items.stream()
                    .map(i -> StockItem.newBuilder()
                            .setSkuId(String.valueOf(i.skuId()))
                            .setQuantity(String.valueOf(i.quantity())).build())
                    .toList();

            String payloadJson = serializePayload(items);
            StockTxRecordEntity initRecord = new StockTxRecordEntity();
            initRecord.setStockTxId(stockTxId);
            initRecord.setPhase(OrderConstants.STOCK_TX_PHASE_DEDUCT);
            initRecord.setStatus(OrderConstants.STOCK_TX_STATUS_INIT);
            initRecord.setPayloadSnapshot(payloadJson);
            initRecord.setRetryCount(0);
            stockTxRecordRepository.insert(initRecord);

            StockOperationResponse deductResponse;
            try {
                deductResponse = productGrpcClient.deductStock(stockTxId, stockItems);
            } catch (Exception e) {
                log.error("OrderService.createOrder.deductStock.error", "扣庫存 gRPC 失敗", e);
                stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT,
                        OrderConstants.STOCK_TX_STATUS_FAILED, e.getMessage(), 60);
                throw new OrderBusinessException(GrpcResponseCode.SERVICE_UNAVAILABLE, "庫存服務不可用，請稍後重試");
            }

            StockOperationStatus deductOpStatus2;
            try {
                deductOpStatus2 = StockOperationStatus.fromValue(deductResponse.getStatus());
            } catch (IllegalArgumentException e) {
                stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT,
                        OrderConstants.STOCK_TX_STATUS_FAILED,
                        deductResponse.getStatus() + ": " + deductResponse.getMessage(), 60);
                throw new OrderBusinessException(GrpcResponseCode.INTERNAL_ERROR, "庫存扣減失敗（未知 status）: " + deductResponse.getStatus());
            }
            switch (deductOpStatus2) {
                case SUCCESS, ALREADY_APPLIED -> { }
                case INSUFFICIENT_STOCK -> {
                    stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT,
                            OrderConstants.STOCK_TX_STATUS_FAILED, "庫存不足", 0);
                    List<InsufficientStockException.Item> insufficientItems = deductResponse.getInsufficientItemsList().stream()
                            .map(item -> new InsufficientStockException.Item(
                                    item.getSkuId(), item.getRequestedQty(), item.getAvailableQty()))
                            .toList();
                    throw new InsufficientStockException(deductResponse.getMessage(), insufficientItems);
                }
                default -> {
                    stockTxRecordRepository.updateFailed(stockTxId, OrderConstants.STOCK_TX_PHASE_DEDUCT,
                            OrderConstants.STOCK_TX_STATUS_FAILED,
                            deductResponse.getStatus() + ": " + deductResponse.getMessage(), 60);
                    throw new OrderBusinessException(GrpcResponseCode.INTERNAL_ERROR, "庫存扣減失敗: " + deductResponse.getMessage());
                }
            }

            String orderNo;
            try {
                orderNo = orderCreationTxHandler.createOrderInTxExtended(buyerId, storeId, items,
                        totalOriginalAmount, totalActualAmount, stockTxId, checkoutId,
                        deliveryTemp, shippingFee,
                        recipientName, recipientPhone, shippingAddress, shippingNote,
                        orderRemark, merId, discountAmount, invoiceSnapshot, policySnapshot);
            } catch (Exception e) {
                log.error("OrderService.createOrder.dbTx.error", "建單 DB 交易失敗，執行庫存補償", e);
                compensateStock(stockTxId, stockItems);
                throw e;
            }

            log.info("OrderService.createOrder.success", "建立訂單成功", "orderNo", orderNo);
            ordersCreatedCounter.increment();

            if (checkoutId != null && !checkoutId.isEmpty()) {
                cleanupCartAfterOrderCreation(buyerId, checkoutId, orderNo);
            }

            return orderNo;
        } catch (Exception e) {
            if (cartLocked) {
                cartGrpcClient.checkoutUnlock(buyerId, checkoutId);
            }
            throw e;
        }
    }

    public record CreateOrderItemParam(
            UUID skuId,
            String skuName,
            int quantity,
            long unitPrice,
            long listPrice,
            long shareDiscount,
            String imageObjectKey,
            UUID productId,
            String productName
    ) {
        public static CreateOrderItemParam catalog(
                UUID skuId, String skuName, int quantity, long unitPrice, long listPrice,
                long shareDiscount, String imageObjectKey, UUID productId, String productName) {
            java.util.Objects.requireNonNull(skuId, "catalog 明細的 skuId 不可為空");
            return new CreateOrderItemParam(skuId, skuName, quantity, unitPrice, listPrice,
                    shareDiscount, imageObjectKey, productId, productName);
        }
    }

    public record CreateOrderParams(
            long buyerId,
            long storeId,
            List<CreateOrderItemParam> items,
            long totalOriginalAmount,
            long totalActualAmount,
            String checkoutId,
            String deliveryTemp,
            long shippingFee,
            String recipientName,
            String recipientPhone,
            String shippingAddress,
            String shippingNote,
            String orderRemark,
            String merId,
            long discountAmount,
            io.github.will413028.hawkr.order.checkout.InvoiceIntakeResolver.Snapshot invoiceSnapshot,
            io.github.will413028.hawkr.order.checkout.OrderPolicySnapshot policySnapshot
    ) {}

    private record PayloadItem(UUID skuId, int quantity) {}
}
