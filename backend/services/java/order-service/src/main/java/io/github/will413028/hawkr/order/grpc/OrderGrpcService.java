package io.github.will413028.hawkr.order.grpc;

import io.github.will413028.hawkr.common.grpc.DelegationCapability;
import io.github.will413028.hawkr.common.grpc.DelegationContext;
import io.github.will413028.hawkr.common.grpc.DelegationDeniedException;
import io.github.will413028.hawkr.common.grpc.GrpcAuthContext;
import io.github.will413028.hawkr.common.obs.grpc.GrpcErrorHandler;
import io.github.will413028.hawkr.common.grpc.GrpcServiceHelper;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.AccountType;
import io.github.will413028.hawkr.common.utils.code.ProviderSource;
import io.github.will413028.hawkr.common.utils.proto.ProtoConversionUtils;
import io.github.will413028.hawkr.order.checkout.CheckoutService;
import io.github.will413028.hawkr.order.service.CouponReleaseService;
import io.github.will413028.hawkr.order.entity.*;
import io.github.will413028.hawkr.order.exception.CheckoutExpiredException;
import io.github.will413028.hawkr.order.exception.CheckoutPriceChangedException;
import io.github.will413028.hawkr.common.utils.code.CartItemUnavailableReason;
import io.github.will413028.hawkr.order.exception.InsufficientStockException;
import io.github.will413028.hawkr.order.exception.UnavailableItemsException;
import io.github.will413028.hawkr.order.exception.InvalidStatusException;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.order.exception.OrderNotFoundException;
import io.github.will413028.hawkr.order.grpc.client.PaymentGrpcClient;
import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.payment.grpc.GetPaymentResponse;
import io.github.will413028.hawkr.payment.grpc.PaymentDetail;
import io.github.will413028.hawkr.buyer.grpc.BuyerDisplay;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import io.github.will413028.hawkr.common.config.MediaUrlProperties;
import io.github.will413028.hawkr.order.grpc.converter.OrderProtoConverter;
import io.github.will413028.hawkr.order.mq.OrderEventPublisher;
import io.github.will413028.hawkr.order.repository.OrderItemRepository;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import io.github.will413028.hawkr.order.service.OrderService;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.util.MaskUtils;
import io.github.will413028.hawkr.order.grpc.*;
import io.grpc.Status;
import io.grpc.StatusRuntimeException;
import io.grpc.stub.StreamObserver;
import net.devh.boot.grpc.server.service.GrpcService;
import org.slf4j.MDC;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.CodeMetaValidator;
import io.github.will413028.hawkr.common.utils.code.InvoiceCarrierSelectionMode;
import io.github.will413028.hawkr.common.utils.code.InvoiceDocumentKind;
import org.springframework.dao.DuplicateKeyException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;

import io.github.will413028.hawkr.order.grpc.OrderServiceGrpc;

@GrpcService
public class OrderGrpcService extends OrderServiceGrpc.OrderServiceImplBase {
    private static final ObsLogger log = ObsLogger.forClass(OrderGrpcService.class);

    private final OrderService orderService;
    private final CheckoutService checkoutService;
    private final CouponReleaseService couponReleaseService;
    private final OrderRepository orderRepository;
    private final OrderItemRepository orderItemRepository;
    private final PaymentGrpcClient paymentGrpcClient;
    private final SellerGrpcClient sellerGrpcClient;
    private final BuyerGrpcClient buyerGrpcClient;
    private final io.github.will413028.hawkr.order.grpc.client.MediaGrpcClient mediaGrpcClient;
    private final MediaUrlProperties mediaUrlProperties;
    private final io.github.will413028.hawkr.order.repository.GrantPaymentTaskRepository grantPaymentTaskRepository;
    private final io.github.will413028.hawkr.order.repository.OrderInvoiceSnapshotRepository orderInvoiceSnapshotRepository;
    private final OrderEventPublisher eventPublisher;

    public OrderGrpcService(OrderService orderService, CheckoutService checkoutService,
                            CouponReleaseService couponReleaseService,
                            OrderRepository orderRepository, OrderItemRepository orderItemRepository,
                            PaymentGrpcClient paymentGrpcClient,
                            SellerGrpcClient sellerGrpcClient, BuyerGrpcClient buyerGrpcClient,
                            io.github.will413028.hawkr.order.grpc.client.MediaGrpcClient mediaGrpcClient,
                            MediaUrlProperties mediaUrlProperties,
                            io.github.will413028.hawkr.order.repository.GrantPaymentTaskRepository grantPaymentTaskRepository,
                            io.github.will413028.hawkr.order.repository.OrderInvoiceSnapshotRepository orderInvoiceSnapshotRepository,
                            OrderEventPublisher eventPublisher) {
        this.orderService = orderService;
        this.checkoutService = checkoutService;
        this.couponReleaseService = couponReleaseService;
        this.orderRepository = orderRepository;
        this.orderItemRepository = orderItemRepository;
        this.paymentGrpcClient = paymentGrpcClient;
        this.sellerGrpcClient = sellerGrpcClient;
        this.buyerGrpcClient = buyerGrpcClient;
        this.mediaGrpcClient = mediaGrpcClient;
        this.mediaUrlProperties = mediaUrlProperties;
        this.grantPaymentTaskRepository = grantPaymentTaskRepository;
        this.orderInvoiceSnapshotRepository = orderInvoiceSnapshotRepository;
        this.eventPublisher = eventPublisher;
    }

    private Map<Long, BuyerDisplay> fetchBuyerDisplayQuietly(List<Long> buyerIds) {
        if (buyerIds == null || buyerIds.isEmpty()) {
            return Collections.emptyMap();
        }
        try {
            return buyerGrpcClient.batchGetBuyerDisplayByBuyerIds(buyerIds);
        } catch (Exception e) {
            log.warn("OrderGrpcService.fetchBuyerDisplay.fallback",
                    "買家資訊聚合失敗", "count", String.valueOf(buyerIds.size()));
            return Collections.emptyMap();
        }
    }

    private Map<Long, SellerMeta> fetchSellerMetaQuietly(List<Long> storeIds) {
        if (storeIds == null || storeIds.isEmpty()) {
            return Collections.emptyMap();
        }
        try {
            return sellerGrpcClient.batchGetSellerMeta(storeIds);
        } catch (Exception e) {
            log.warn("OrderGrpcService.fetchSellerMeta.fallback",
                    "賣家資訊聚合失敗", "count", String.valueOf(storeIds.size()));
            return Collections.emptyMap();
        }
    }

    private record ProviderPair(String status, String message) {
        static final ProviderPair EMPTY = new ProviderPair("", "");
    }

    private static final java.util.Set<String> STATUS_PAYMENT_SOURCE = java.util.Set.of(
            io.github.will413028.hawkr.common.utils.code.OrderStatus.PENDING_PAYMENT.value()
    );
    private static final java.util.Set<String> STATUS_REFUND_SOURCE = java.util.Set.of(
            io.github.will413028.hawkr.common.utils.code.OrderStatus.PARTIALLY_REFUNDED.value(),
            io.github.will413028.hawkr.common.utils.code.OrderStatus.FULLY_REFUNDED.value()
    );
    private Map<String, ProviderPair> resolveProviderStatusMap(List<OrderEntity> orders) {
        Map<String, ProviderPair> out = new java.util.HashMap<>();
        if (orders == null || orders.isEmpty()) return out;

        List<String> paymentOrderNos = new java.util.ArrayList<>();
        List<String> refundOrderNos = new java.util.ArrayList<>();

        for (OrderEntity o : orders) {
            String s = o.getStatus();
            if (s == null) continue;
            if (STATUS_PAYMENT_SOURCE.contains(s)) {
                paymentOrderNos.add(o.getOrderNo());
            } else if (STATUS_REFUND_SOURCE.contains(s)) {
                refundOrderNos.add(o.getOrderNo());
            }
        }

        mergePaymentProvider(paymentOrderNos, out);
        mergeRefundProvider(refundOrderNos, out);
        return out;
    }

    private void mergePaymentProvider(List<String> orderNos, Map<String, ProviderPair> out) {
        if (orderNos.isEmpty()) return;
        try {
            var resp = paymentGrpcClient.batchGetProviderStatusByOrderIds(orderNos);
            resp.getEntriesMap().forEach((k, v) ->
                    out.put(k, new ProviderPair(v.getProviderStatus(), v.getProviderMessage())));
        } catch (Exception e) {
            log.warn("OrderGrpcService.providerStatus.payment.fallback",
                    "Payment provider 聚合失敗: " + e.getMessage());
        }
    }

    private void mergeRefundProvider(List<String> orderNos, Map<String, ProviderPair> out) {
        if (orderNos.isEmpty()) return;
        try {
            var resp = paymentGrpcClient.batchGetRefundProviderStatusByOrderIds(orderNos);
            resp.getEntriesMap().forEach((k, v) ->
                    out.put(k, new ProviderPair(v.getProviderStatus(), v.getProviderMessage())));
        } catch (Exception e) {
            log.warn("OrderGrpcService.providerStatus.refund.fallback",
                    "Refund provider 聚合失敗: " + e.getMessage());
        }
    }

    private ProviderPair resolveProviderStatusFor(OrderEntity order) {
        Map<String, ProviderPair> map = resolveProviderStatusMap(List.of(order));
        return map.getOrDefault(order.getOrderNo(), ProviderPair.EMPTY);
    }

    private static OrderDetailView enrichProvider(OrderDetailView base, ProviderPair pair) {
        if (pair == null || (pair.status().isEmpty() && pair.message().isEmpty())) {
            return base;
        }
        return base.toBuilder()
                .setProviderStatus(pair.status())
                .setProviderMessage(pair.message())
                .build();
    }

    private static OrderSummaryView enrichProvider(OrderSummaryView base, ProviderPair pair) {
        if (pair == null || (pair.status().isEmpty() && pair.message().isEmpty())) {
            return base;
        }
        return base.toBuilder()
                .setProviderStatus(pair.status())
                .setProviderMessage(pair.message())
                .build();
    }

    private String getCdnBaseUrl() {
        return mediaUrlProperties.getBaseUrl();
    }

    @Override
    public void createOrder(CreateOrderRequest request, StreamObserver<CreateOrderResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            List<OrderService.CreateOrderItemParam> items = request.getItemsList().stream()
                    .map(i -> {
                        long unitPrice = ProtoConversionUtils.parseLongRequired(i.getUnitPrice(), "unitPrice");
                        long listPrice = i.getListPrice().isEmpty()
                                ? unitPrice
                                : ProtoConversionUtils.parseLongRequired(i.getListPrice(), "listPrice");
                        return OrderService.CreateOrderItemParam.catalog(
                            ProtoConversionUtils.parseUuidRequired(i.getSkuId(), "skuId"),
                            i.getSkuName(),
                            ProtoConversionUtils.parseIntRequired(i.getQuantity(), "quantity"),
                            unitPrice,
                            listPrice,
                            0L,
                            "",
                            i.getProductId().isEmpty() ? null : ProtoConversionUtils.parseUuidRequired(i.getProductId(), "productId"),
                            i.getProductName()
                        );
                    })
                    .toList();

            String orderNo = orderService.createOrder(
                    buyerId,
                    ProtoConversionUtils.parseLongRequired(request.getStoreId(), "storeId"),
                    items,
                    ProtoConversionUtils.parseLongRequired(request.getTotalOriginalAmount(), "totalOriginalAmount"),
                    ProtoConversionUtils.parseLongRequired(request.getTotalActualAmount(), "totalActualAmount"),
                    request.getCheckoutId(),
                    request.getDeliveryTemp().isEmpty() ? null : request.getDeliveryTemp()
            );

            responseObserver.onNext(CreateOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("建立成功")
                    .setData(CreateOrderData.newBuilder().setOrderNo(orderNo).build())
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(CreateOrderResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (InsufficientStockException e) {
            responseObserver.onNext(CreateOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.INSUFFICIENT_STOCK.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CreateOrderResponse.newBuilder(), e, "OrderGrpcService", "createOrder", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void createRfqOrder(CreateRfqOrderRequest request,
                               StreamObserver<CreateRfqOrderResponse> responseObserver) {
        try {
            if (!GrpcAuthContext.isInternalCall()) {
                throw Status.PERMISSION_DENIED
                        .withDescription("CreateRfqOrder 僅接受內部服務呼叫")
                        .asRuntimeException();
            }

            OrderService.RfqOrderResult result = orderService.createRfqOrder(
                    request.getBuyerId(),
                    ProtoConversionUtils.parseLongRequired(request.getStoreId(), "storeId"),
                    ProtoConversionUtils.parseLongRequired(request.getAcceptanceId(), "acceptanceId"),
                    ProtoConversionUtils.parseLongRequired(request.getTotalAmount(), "totalAmount"),
                    OrderConstants.CHECKOUT_SHIPPING_FEE,
                    request.getSkuId().isEmpty()
                            ? null
                            : ProtoConversionUtils.parseUuidRequired(request.getSkuId(), "skuId"),
                    request.getSkuName(),
                    ProtoConversionUtils.parseLongRequired(request.getUnitPrice(), "unitPrice"),
                    request.getDeliveryTemp().isEmpty() ? null : request.getDeliveryTemp(),
                    request.getLane());

            CreateRfqOrderData.Builder data = CreateRfqOrderData.newBuilder()
                    .setOrderNo(result.orderNo())
                    .setReplayed(result.replayed());
            if (result.paymentDeadline() != null) {
                data.setPaymentDeadline(DateTimeUtils.formatIso8601(result.paymentDeadline()));
            }
            responseObserver.onNext(CreateRfqOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("建立成功")
                    .setData(data.build())
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(CreateRfqOrderResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CreateRfqOrderResponse.newBuilder(), e,
                    "OrderGrpcService", "createRfqOrder", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void cancelOrder(CancelOrderRequest request, StreamObserver<CancelOrderResponse> responseObserver) {
        MDC.put("order_no", request.getOrderNo());
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            orderService.cancelOrder(buyerId, request.getOrderNo());
            closePaymentForOrder(request.getOrderNo());
            releaseCouponForOrder(request.getOrderNo());

            responseObserver.onNext(CancelOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("取消成功")
                    .setSuccess(true)
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(CancelOrderResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .setSuccess(false)
                    .build());
            responseObserver.onCompleted();
        } catch (OrderNotFoundException e) {
            responseObserver.onNext(CancelOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage(e.getMessage())
                    .setSuccess(false)
                    .build());
            responseObserver.onCompleted();
        } catch (InvalidStatusException e) {
            responseObserver.onNext(CancelOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_STATUS.code())
                    .setMessage(e.getMessage())
                    .setSuccess(false)
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CancelOrderResponse.newBuilder(), e, "OrderGrpcService", "cancelOrder", GrpcResponseCode.INTERNAL_ERROR);
        } finally {
            MDC.remove("order_no");
        }
    }

    @Override
    public void getMyOrders(GetMyOrdersRequest request, StreamObserver<GetMyOrdersResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            int page = ProtoConversionUtils.parseIntRequired(request.getPage().getPage(), "page");
            int size = ProtoConversionUtils.parseIntRequired(request.getPage().getSize(), "size");

            List<OrderEntity> orders = orderService.getMyOrders(buyerId, request.getStatusFilter(), page, size);
            long total = orderService.countMyOrders(buyerId, request.getStatusFilter());

            List<Long> sellerIds = orders.stream().map(OrderEntity::getStoreId).distinct().toList();
            Map<Long, SellerMeta> sellerMetaMap = fetchSellerMetaQuietly(sellerIds);
            String cdnBaseUrl = getCdnBaseUrl();

            Map<String, ProviderPair> providerMap = resolveProviderStatusMap(orders);
            List<OrderSummaryView> summaries = orders.stream()
                    .map(o -> {
                        OrderSummaryView base = OrderProtoConverter.toSummaryView(
                                o, orderService.getOrderItems(o.getOrderNo()),
                                sellerMetaMap.get(o.getStoreId()), null, cdnBaseUrl, false);
                        return enrichProvider(base, providerMap.get(o.getOrderNo()));
                    })
                    .toList();

            responseObserver.onNext(GetMyOrdersResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .addAllOrders(summaries)
                    .setMeta(OrderProtoConverter.toPageMeta(page, size, total))
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(GetMyOrdersResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetMyOrdersResponse.newBuilder(), e, "OrderGrpcService", "getMyOrders", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getMyOrderStatusCounts(GetMyOrderStatusCountsRequest request, StreamObserver<GetMyOrderStatusCountsResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            List<OrderStatusCountResult> counts = orderService.getMyOrderStatusCounts(buyerId);

            GetMyOrderStatusCountsResponse.Builder builder = GetMyOrderStatusCountsResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message());
            long total = 0;
            for (OrderStatusCountResult c : counts) {
                builder.addCounts(OrderStatusCount.newBuilder()
                        .setStatus(c.getStatus())
                        .setCount(Long.toString(c.getCount()))
                        .build());
                total += c.getCount();
            }
            builder.setTotal(Long.toString(total));

            responseObserver.onNext(builder.build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(GetMyOrderStatusCountsResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetMyOrderStatusCountsResponse.newBuilder(), e, "OrderGrpcService", "getMyOrderStatusCounts", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getOrder(GetOrderRequest request, StreamObserver<GetOrderResponse> responseObserver) {
        MDC.put("order_no", request.getOrderNo());
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            OrderEntity order = orderService.getOrderByNo(request.getOrderNo());
            if (order.getBuyerId() != buyerId) {
                throw new OrderNotFoundException(request.getOrderNo());
            }

            List<OrderItemEntity> items = orderService.getOrderItems(request.getOrderNo());
            List<RefundRequestEntity> refunds = orderService.getRefundHistory(request.getOrderNo());

            Map<Long, SellerMeta> sellerMetaMap = fetchSellerMetaQuietly(List.of(order.getStoreId()));
            SellerMeta sellerMeta = sellerMetaMap.get(order.getStoreId());
            String cdnBaseUrl = getCdnBaseUrl();

            OrderDetailView baseDetail = OrderProtoConverter.toDetailView(
                    order, items, refunds, sellerMeta, null, cdnBaseUrl, false);
            OrderDetailView detail = enrichProvider(baseDetail, resolveProviderStatusFor(order));

            responseObserver.onNext(GetOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(detail)
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(GetOrderResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (OrderNotFoundException e) {
            responseObserver.onNext(GetOrderResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetOrderResponse.newBuilder(), e, "OrderGrpcService", "getOrder", GrpcResponseCode.INTERNAL_ERROR);
        } finally {
            MDC.remove("order_no");
        }
    }

    @Override
    public void confirmReceipt(ConfirmReceiptRequest request, StreamObserver<ConfirmReceiptResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            java.util.List<String> stagedTokens = request.getStagedTokensList();
            java.util.List<String> assetIds = new java.util.ArrayList<>();
            String receiptPhotoKeysJson = null;
            if (!stagedTokens.isEmpty()) {
                java.util.List<io.github.will413028.hawkr.media.grpc.FinalizedAsset> assets;
                try {
                    assets = mediaGrpcClient.finalizeImages(stagedTokens,
                            io.github.will413028.hawkr.common.utils.code.AssetReferenceType.ORDER_RECEIPT.value());
                } catch (Exception fe) {
                    log.error("OrderGrpcService.confirmReceipt.finalize.error",
                            "收貨照片轉正失敗 orderNo=" + request.getOrderNo()
                                    + " err=" + fe.getClass().getSimpleName() + ":" + fe.getMessage(), fe);
                    responseObserver.onNext(ConfirmReceiptResponse.newBuilder()
                            .setCode(GrpcResponseCode.INTERNAL_ERROR.code())
                            .setMessage("收貨照片上傳失敗，請稍後再試")
                            .setSuccess(false)
                            .build());
                    responseObserver.onCompleted();
                    return;
                }
                java.util.List<String> keys = new java.util.ArrayList<>();
                for (io.github.will413028.hawkr.media.grpc.FinalizedAsset a : assets) {
                    assetIds.add(a.getAssetId());
                    keys.add(a.getObjectKey());
                }
                try {
                    receiptPhotoKeysJson = new com.fasterxml.jackson.databind.ObjectMapper()
                            .writeValueAsString(keys);
                } catch (Exception je) {
                    receiptPhotoKeysJson = null;
                }
            }

            if (!assetIds.isEmpty()) {
                try {
                    mediaGrpcClient.linkImages(
                            io.github.will413028.hawkr.common.utils.code.AssetReferenceType.ORDER_RECEIPT.value(),
                            request.getOrderNo(), assetIds);
                } catch (Exception le) {
                    log.error("OrderGrpcService.confirmReceipt.link.error",
                            "收貨照片引用建立失敗 orderNo=" + request.getOrderNo()
                                    + " err=" + le.getClass().getSimpleName() + ":" + le.getMessage(), le);
                    responseObserver.onNext(ConfirmReceiptResponse.newBuilder()
                            .setCode(GrpcResponseCode.INTERNAL_ERROR.code())
                            .setMessage("收貨照片上傳失敗，請稍後再試")
                            .setSuccess(false)
                            .build());
                    responseObserver.onCompleted();
                    return;
                }
            }

            orderService.confirmReceipt(buyerId, request.getOrderNo(), receiptPhotoKeysJson);

            responseObserver.onNext(ConfirmReceiptResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("確認收貨成功")
                    .setSuccess(true)
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ConfirmReceiptResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .setSuccess(false)
                    .build());
            responseObserver.onCompleted();
        } catch (OrderNotFoundException e) {
            responseObserver.onNext(ConfirmReceiptResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage(e.getMessage())
                    .setSuccess(false)
                    .build());
            responseObserver.onCompleted();
        } catch (InvalidStatusException e) {
            responseObserver.onNext(ConfirmReceiptResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_STATUS.code())
                    .setMessage(e.getMessage())
                    .setSuccess(false)
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, ConfirmReceiptResponse.newBuilder(), e, "OrderGrpcService", "confirmReceipt", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getSellerOrders(GetSellerOrdersRequest request, StreamObserver<GetSellerOrdersResponse> responseObserver) {
        try {
            DelegationContext delegation = delegationOrNull(request.hasDelegation(), request.getDelegation());
            GrpcAuthContext.requireSellerOrDelegated(delegation, request.getStoreId(),
                    DelegationCapability.ORDERS_READ);
            long storeId = request.getStoreId();

            int page = ProtoConversionUtils.parseIntRequired(request.getPage().getPage(), "page");
            int size = ProtoConversionUtils.parseIntRequired(request.getPage().getSize(), "size");

            long buyerId = ProtoConversionUtils.parseLongOrDefault(request.getBuyerId(), 0L);

            SellerOrderQuery query = orderService.sellerOrderQuery(storeId, buyerId,
                    request.getStatusFilter(), request.getKeyword(),
                    request.getDateFrom(), request.getDateTo());
            List<OrderEntity> orders = orderService.getSellerOrders(query, page, size);
            long total = orderService.countSellerOrders(query);

            Map<Long, SellerMeta> sellerMetaMap = fetchSellerMetaQuietly(List.of(storeId));
            List<Long> buyerIds = orders.stream().map(OrderEntity::getBuyerId).distinct().toList();
            Map<Long, BuyerDisplay> buyerDisplayMap = fetchBuyerDisplayQuietly(buyerIds);
            String cdnBaseUrl = getCdnBaseUrl();

            Map<String, ProviderPair> providerMap = resolveProviderStatusMap(orders);

            List<OrderSummaryView> summaries = orders.stream()
                    .map(o -> {
                        OrderSummaryView base = OrderProtoConverter.toSummaryView(o,
                                orderService.getOrderItems(o.getOrderNo()),
                                sellerMetaMap.get(o.getStoreId()),
                                buyerDisplayMap.get(o.getBuyerId()), cdnBaseUrl, true);
                        return enrichProvider(base, providerMap.get(o.getOrderNo()));
                    })
                    .map(s -> delegation != null ? applyDelegatedProjection(s) : s)
                    .toList();

            responseObserver.onNext(GetSellerOrdersResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .addAllOrders(summaries)
                    .setMeta(OrderProtoConverter.toPageMeta(page, size, total))
                    .build());
            responseObserver.onCompleted();
        } catch (DelegationDeniedException e) {
            log.warn("OrderGrpcService.getSellerOrders.delegationDenied", "代行判定失敗 code=" + e.code());
            responseObserver.onNext(GetSellerOrdersResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(GetSellerOrdersResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetSellerOrdersResponse.newBuilder(), e, "OrderGrpcService", "getSellerOrders", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getSellerOrderDetail(GetSellerOrderDetailRequest request, StreamObserver<GetSellerOrderDetailResponse> responseObserver) {
        try {
            DelegationContext delegation = delegationOrNull(request.hasDelegation(), request.getDelegation());
            GrpcAuthContext.requireSellerOrDelegated(delegation, request.getStoreId(),
                    DelegationCapability.ORDERS_READ);

            boolean reveal = request.getRevealRecipientContact();
            if (reveal) {
                if (delegation == null) {
                    responseObserver.onNext(GetSellerOrderDetailResponse.newBuilder()
                            .setCode(GrpcResponseCode.INVALID_PARAM.code())
                            .setMessage("reveal_recipient_contact 僅適用於代行讀取")
                            .build());
                    responseObserver.onCompleted();
                    return;
                }
                if (delegation.getAuditLogId().isEmpty()) {
                    throw new DelegationDeniedException(
                            GrpcResponseCode.DELEGATION_INTERNAL_CONTRACT_MISMATCH,
                            "PII 揭露必須帶稽核列 ID");
                }
            }
            long storeId = request.getStoreId();

            OrderEntity order = orderService.getOrderByNo(request.getOrderNo());
            if (order.getStoreId() != storeId) {
                throw new OrderNotFoundException(request.getOrderNo());
            }

            List<OrderItemEntity> items = orderService.getOrderItems(request.getOrderNo());
            List<RefundRequestEntity> refunds = orderService.getRefundHistory(request.getOrderNo());

            Map<Long, SellerMeta> sellerMetaMap = fetchSellerMetaQuietly(List.of(order.getStoreId()));
            SellerMeta sellerMeta = sellerMetaMap.get(order.getStoreId());
            Map<Long, BuyerDisplay> buyerDisplayMap = fetchBuyerDisplayQuietly(List.of(order.getBuyerId()));
            BuyerDisplay buyerDisplay = buyerDisplayMap.get(order.getBuyerId());
            String cdnBaseUrl = getCdnBaseUrl();

            OrderDetailView baseDetail = OrderProtoConverter.toDetailView(
                    order, items, refunds, sellerMeta, buyerDisplay, cdnBaseUrl, true);
            OrderDetailView detail = enrichProvider(baseDetail, resolveProviderStatusFor(order));
            if (delegation != null) {
                detail = applyDelegatedProjection(detail, reveal);
            }

            responseObserver.onNext(GetSellerOrderDetailResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(detail)
                    .build());
            responseObserver.onCompleted();
        } catch (DelegationDeniedException e) {
            log.warn("OrderGrpcService.getSellerOrderDetail.delegationDenied", "代行判定失敗 code=" + e.code());
            responseObserver.onNext(GetSellerOrderDetailResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(GetSellerOrderDetailResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (OrderNotFoundException e) {
            responseObserver.onNext(GetSellerOrderDetailResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetSellerOrderDetailResponse.newBuilder(), e, "OrderGrpcService", "getSellerOrderDetail", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    private static DelegationContext delegationOrNull(boolean present, DelegationContext delegation) {
        return present ? delegation : null;
    }

    private static OrderSummaryView applyDelegatedProjection(OrderSummaryView summary) {
        return summary.toBuilder()
                .setShippingAddress(nullToEmpty(MaskUtils.maskAddressToDistrict(summary.getShippingAddress())))
                .clearPickupStoreName()
                .clearProviderStatus()
                .clearProviderMessage()
                .build();
    }

    private static OrderDetailView applyDelegatedProjection(OrderDetailView detail, boolean reveal) {
        OrderDetailView.Builder builder = detail.toBuilder()
                .clearShipmentNo()
                .clearReceiptPhotoKeys()
                .clearPickupStoreName()
                .clearCvsStoreId()
                .clearTransactionId()
                .clearProviderStatus()
                .clearProviderMessage()
                .clearRefundHistory();
        if (!reveal) {
            builder.setRecipientPhone(nullToEmpty(MaskUtils.maskPhone(detail.getRecipientPhone())))
                    .setShippingAddress(nullToEmpty(MaskUtils.maskAddressToDistrict(detail.getShippingAddress())));
        }
        return builder.build();
    }

    private static String emptyToNull(String value) {
        return (value == null || value.isBlank()) ? null : value;
    }

    private static Long emptyToNullLong(String value) {
        return (value == null || value.isBlank()) ? null : Long.valueOf(value.trim());
    }

    private static String nullToEmpty(String value) {
        return value != null ? value : "";
    }

    @Override
    public void getOrderForPayment(GetOrderForPaymentRequest request, StreamObserver<GetOrderForPaymentResponse> responseObserver) {
        try {
            String orderNo = request.getOrderNo();
            log.info("OrderGrpcService.getOrderForPayment.start", "取得訂單付款資訊",
                    "order_no", orderNo);

            OrderEntity order = orderRepository.findByOrderNo(orderNo);
            if (order == null) {
                responseObserver.onNext(GetOrderForPaymentResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage(GrpcResponseCode.NOT_FOUND.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            OrderItemEntity firstItem = orderItemRepository.findFirstByOrderNo(orderNo);
            String productName = (firstItem != null) ? firstItem.getSkuName() : "";

            long amount = order.getTotalActualAmount();

            OrderPaymentInfo info = OrderPaymentInfo.newBuilder()
                    .setOrderNo(order.getOrderNo())
                    .setMerId(order.getMerId() != null ? order.getMerId() : "")
                    .setAmount(String.valueOf(amount))
                    .setBuyerId(String.valueOf(order.getBuyerId()))
                    .setStatus(order.getStatus())
                    .setProductName(productName)
                    .setStoreId(String.valueOf(order.getStoreId()))
                    .build();

            responseObserver.onNext(GetOrderForPaymentResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(info)
                    .build());
            responseObserver.onCompleted();

            log.info("OrderGrpcService.getOrderForPayment.done", "取得訂單付款資訊完成",
                    "order_no", orderNo);
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetOrderForPaymentResponse.newBuilder(), e, "OrderGrpcService", "getOrderForPayment", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getOrderForReview(GetOrderForReviewRequest request, StreamObserver<GetOrderForReviewResponse> responseObserver) {
        try {
            String orderNo = request.getOrderNo();

            OrderEntity order = orderRepository.findByOrderNo(orderNo);
            if (order == null) {
                responseObserver.onNext(GetOrderForReviewResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage(GrpcResponseCode.NOT_FOUND.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<OrderItemEntity> items = orderItemRepository.findByOrderNo(orderNo);

            responseObserver.onNext(GetOrderForReviewResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(OrderProtoConverter.toOrderForReviewData(order))
                    .addAllItems(OrderProtoConverter.toOrderItemsForReview(items, getCdnBaseUrl()))
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetOrderForReviewResponse.newBuilder(), e, "OrderGrpcService", "getOrderForReview", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void checkoutValidate(CheckoutValidateRequest request, StreamObserver<CheckoutValidateResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            CheckoutValidateData data = checkoutService.validate(buyerId, request.getItemsList());

            responseObserver.onNext(CheckoutValidateResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(data)
                    .build());
            responseObserver.onCompleted();
        } catch (OrderBusinessException e) {
            responseObserver.onNext(CheckoutValidateResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(CheckoutValidateResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CheckoutValidateResponse.newBuilder(), e, "OrderGrpcService", "checkoutValidate", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void checkoutPreview(CheckoutPreviewRequest request, StreamObserver<CheckoutPreviewResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);
            long buyerId = request.getBuyerId();

            CheckoutPreviewData data = checkoutService.preview(
                    request.getItemsList(),
                    request.getDeliveryTemp(),
                    request.getCouponTemplateId(),
                    buyerId,
                    request.getConsolidated()
            );

            responseObserver.onNext(CheckoutPreviewResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(data)
                    .build());
            responseObserver.onCompleted();
        } catch (UnavailableItemsException e) {
            CheckoutPreviewData.Builder dataBuilder = CheckoutPreviewData.newBuilder();
            for (var u : e.getItems()) {
                dataBuilder.addUnavailableItems(UnavailableItem.newBuilder()
                        .setSkuId(u.skuId())
                        .setSkuName(u.skuName())
                        .setReason(u.reason())
                        .setRequestedQty(u.requestedQty())
                        .setAvailableQty(u.availableQty())
                        .build());
            }
            responseObserver.onNext(CheckoutPreviewResponse.newBuilder()
                    .setCode(GrpcResponseCode.INSUFFICIENT_STOCK.code())
                    .setMessage(e.getMessage())
                    .setData(dataBuilder.build())
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(CheckoutPreviewResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CheckoutPreviewResponse.newBuilder(), e, "OrderGrpcService", "checkoutPreview", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void checkoutConfirm(CheckoutConfirmRequest request, StreamObserver<CheckoutConfirmResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.BUYER);

            CheckoutConfirmData data = checkoutService.confirm(request);

            responseObserver.onNext(CheckoutConfirmResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("建立成功")
                    .setData(data)
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(CheckoutConfirmResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (CheckoutExpiredException e) {
            responseObserver.onNext(CheckoutConfirmResponse.newBuilder()
                    .setCode(GrpcResponseCode.CHECKOUT_EXPIRED.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (CheckoutPriceChangedException e) {
            responseObserver.onNext(CheckoutConfirmResponse.newBuilder()
                    .setCode(GrpcResponseCode.CHECKOUT_PRICE_CHANGED.code())
                    .setMessage(e.getMessage())
                    .setPriceChanged(CheckoutPriceChangedDetail.newBuilder()
                            .setOldTotalAmount(String.valueOf(e.getOldTotalAmount()))
                            .setNewTotalAmount(String.valueOf(e.getNewTotalAmount()))
                            .setChangeReasons(String.join(",", e.getChangeReasons()))
                            .setNewSubtotal(String.valueOf(e.getNewSubtotal()))
                            .setNewShippingFee(String.valueOf(e.getNewShippingFee()))
                            .setNewDiscount(String.valueOf(e.getNewDiscount()))
                            .build())
                    .build());
            responseObserver.onCompleted();
        } catch (UnavailableItemsException e) {
            CheckoutConfirmData.Builder dataBuilder = CheckoutConfirmData.newBuilder();
            for (var u : e.getItems()) {
                dataBuilder.addUnavailableItems(UnavailableItem.newBuilder()
                        .setSkuId(u.skuId())
                        .setSkuName(u.skuName())
                        .setReason(u.reason())
                        .setRequestedQty(u.requestedQty())
                        .setAvailableQty(u.availableQty())
                        .build());
            }
            responseObserver.onNext(CheckoutConfirmResponse.newBuilder()
                    .setCode(GrpcResponseCode.INSUFFICIENT_STOCK.code())
                    .setMessage(e.getMessage())
                    .setData(dataBuilder.build())
                    .build());
            responseObserver.onCompleted();
        } catch (InsufficientStockException e) {
            CheckoutConfirmData.Builder dataBuilder = CheckoutConfirmData.newBuilder();
            for (InsufficientStockException.Item item : e.getItems()) {
                dataBuilder.addUnavailableItems(UnavailableItem.newBuilder()
                        .setSkuId(item.skuId())
                        .setReason(CartItemUnavailableReason.INSUFFICIENT_STOCK.value())
                        .setRequestedQty(item.requestedQty())
                        .setAvailableQty(item.availableQty())
                        .build());
            }
            responseObserver.onNext(CheckoutConfirmResponse.newBuilder()
                    .setCode(GrpcResponseCode.INSUFFICIENT_STOCK.code())
                    .setMessage(e.getMessage())
                    .setData(dataBuilder.build())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CheckoutConfirmResponse.newBuilder(), e, "OrderGrpcService", "checkoutConfirm", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    private void closePaymentForOrder(String orderNo) {
        try {
            paymentGrpcClient.closePaymentByOrderNo(orderNo);
        } catch (Exception e) {
            log.error("OrderGrpcService.closePayment.error", "關閉付款交易失敗（best-effort）: " + e.getMessage(), e);
        }
    }

    private void releaseCouponForOrder(String orderNo) {
        try {
            OrderEntity order = orderRepository.findByOrderNo(orderNo);
            if (order == null) return;
            String couponInstanceId = order.getCouponInstanceId();
            if (couponInstanceId != null && !couponInstanceId.isEmpty()) {
                couponReleaseService.release(orderNo, couponInstanceId);
            }
        } catch (Exception e) {
            log.error("OrderGrpcService.releaseCoupon.error", "釋放優惠券失敗", e);
        }
    }

    @Override
    public void searchOrders(SearchOrdersRequest request, StreamObserver<SearchOrdersResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            int page = ProtoConversionUtils.parseIntRequired(request.getPage().getPage(), "page");
            int size = ProtoConversionUtils.parseIntRequired(request.getPage().getSize(), "size");

            long buyerIdFilter = ProtoConversionUtils.parseLongOrDefault(request.getBuyerId(), 0L);
            long storeIdFilter = ProtoConversionUtils.parseLongOrDefault(request.getStoreId(), 0L);

            List<OrderEntity> orders = orderService.searchOrders(
                    request.getOrderNo(), buyerIdFilter, storeIdFilter, request.getStatus(), page, size);
            long total = orderService.countSearchOrders(
                    request.getOrderNo(), buyerIdFilter, storeIdFilter, request.getStatus());

            List<Long> sellerIds = orders.stream().map(OrderEntity::getStoreId).distinct().toList();
            Map<Long, SellerMeta> sellerMetaMap = fetchSellerMetaQuietly(sellerIds);
            List<Long> buyerIds = orders.stream().map(OrderEntity::getBuyerId).distinct().toList();
            Map<Long, BuyerDisplay> buyerDisplayMap = fetchBuyerDisplayQuietly(buyerIds);
            String cdnBaseUrl = getCdnBaseUrl();

            List<OrderSummaryView> summaries = orders.stream()
                    .map(o -> OrderProtoConverter.toSummaryView(o, orderService.getOrderItems(o.getOrderNo()),
                            sellerMetaMap.get(o.getStoreId()),
                            buyerDisplayMap.get(o.getBuyerId()), cdnBaseUrl, true))
                    .toList();

            responseObserver.onNext(SearchOrdersResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .addAllOrders(summaries)
                    .setMeta(OrderProtoConverter.toPageMeta(page, size, total))
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(SearchOrdersResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, SearchOrdersResponse.newBuilder(), e, "OrderGrpcService", "searchOrders", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getAdminOrderDetail(GetAdminOrderDetailRequest request, StreamObserver<GetAdminOrderDetailResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            OrderEntity order = orderService.getOrderByNo(request.getOrderNo());
            List<OrderItemEntity> items = orderService.getOrderItems(request.getOrderNo());
            List<RefundRequestEntity> refunds = orderService.getRefundHistory(request.getOrderNo());
            List<FinancialLogEntity> financialLogs = orderService.getFinancialLogs(request.getOrderNo());

            Map<Long, SellerMeta> sellerMetaMap = fetchSellerMetaQuietly(List.of(order.getStoreId()));
            SellerMeta sellerMeta = sellerMetaMap.get(order.getStoreId());
            Map<Long, BuyerDisplay> buyerDisplayMap = fetchBuyerDisplayQuietly(List.of(order.getBuyerId()));
            BuyerDisplay buyerDisplay = buyerDisplayMap.get(order.getBuyerId());
            String cdnBaseUrl = getCdnBaseUrl();

            ProviderPair providerPair = resolveProviderStatusFor(order);
            OrderDetailView baseDetailView = OrderProtoConverter.toDetailView(order, items, refunds, sellerMeta, buyerDisplay, cdnBaseUrl, true);
            OrderDetailView enrichedDetailView = enrichProvider(baseDetailView, providerPair);

            AdminOrderDetailData.Builder dataBuilder = AdminOrderDetailData.newBuilder()
                    .setOrderInfo(enrichedDetailView)
                    .addAllLogs(OrderProtoConverter.toFinancialLogViews(financialLogs));

            String source = resolveProviderSource(order.getStatus());
            if (!source.isEmpty() && (!providerPair.status().isEmpty() || !providerPair.message().isEmpty())) {
                AdminProviderContext.Builder pcBuilder = AdminProviderContext.newBuilder()
                        .setProviderSource(source)
                        .setProviderStatus(providerPair.status() == null ? "" : providerPair.status())
                        .setProviderMessage(providerPair.message() == null ? "" : providerPair.message());
                if (ProviderSource.PAYMENT.value().equals(source)) {
                    pcBuilder.setProviderTradeNo(order.getTransactionId() == null ? "" : order.getTransactionId());
                }
                dataBuilder.setProviderContext(pcBuilder.build());
            }

            responseObserver.onNext(GetAdminOrderDetailResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(dataBuilder.build())
                    .build());
            responseObserver.onCompleted();
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(GetAdminOrderDetailResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
            responseObserver.onCompleted();
        } catch (OrderNotFoundException e) {
            responseObserver.onNext(GetAdminOrderDetailResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage(e.getMessage())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetAdminOrderDetailResponse.newBuilder(), e, "OrderGrpcService", "getAdminOrderDetail", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    private static String resolveProviderSource(String status) {
        if (status == null) return "";
        if (STATUS_PAYMENT_SOURCE.contains(status)) return ProviderSource.PAYMENT.value();
        if (STATUS_REFUND_SOURCE.contains(status)) return ProviderSource.PAYMENT_REFUND.value();
        return "";
    }

    @Override
    public void listAbnormalOrdersForAdmin(ListAbnormalOrdersForAdminRequest request,
                                            StreamObserver<ListAbnormalOrdersForAdminResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            int pageNum = ProtoConversionUtils.parseIntOrDefault(request.getPage(), 1);
            int pageSize = Math.min(ProtoConversionUtils.parseIntOrDefault(request.getPageSize(), 20), 100);

            var wrapper = new com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper<OrderEntity>();

            if (org.springframework.util.StringUtils.hasText(request.getStatus())) {
                wrapper.in(OrderEntity::getStatus, java.util.Arrays.asList(request.getStatus().split(",")));
            } else {
                wrapper.eq(OrderEntity::getStatus,
                        io.github.will413028.hawkr.common.utils.code.OrderStatus.SHIPPING_ABNORMAL.value());
            }

            if (org.springframework.util.StringUtils.hasText(request.getBuyerId())) {
                try {
                    wrapper.eq(OrderEntity::getBuyerId, Long.parseLong(request.getBuyerId()));
                } catch (NumberFormatException ignore) {}
            }
            if (org.springframework.util.StringUtils.hasText(request.getStoreId())) {
                try {
                    wrapper.eq(OrderEntity::getStoreId, Long.parseLong(request.getStoreId()));
                } catch (NumberFormatException ignore) {}
            }
            if (org.springframework.util.StringUtils.hasText(request.getPaymentMethod())) {
                wrapper.eq(OrderEntity::getPaymentMethod, request.getPaymentMethod());
            }
            if (org.springframework.util.StringUtils.hasText(request.getShippingMethod())) {
                wrapper.eq(OrderEntity::getShippingMethod, request.getShippingMethod());
            }

            String sort = request.getSort();
            if (!org.springframework.util.StringUtils.hasText(sort)) sort = "updated_at_desc";
            switch (sort) {
                case "updated_at_asc" -> wrapper.orderByAsc(OrderEntity::getUpdatedAt);
                case "created_at_desc" -> wrapper.orderByDesc(OrderEntity::getCreatedAt);
                case "created_at_asc" -> wrapper.orderByAsc(OrderEntity::getCreatedAt);
                default -> wrapper.orderByDesc(OrderEntity::getUpdatedAt);
            }

            com.baomidou.mybatisplus.extension.plugins.pagination.Page<OrderEntity> page =
                    new com.baomidou.mybatisplus.extension.plugins.pagination.Page<>(pageNum, pageSize);
            var result = orderRepository.selectPage(page, wrapper);

            Map<String, ProviderPair> providerMap = resolveProviderStatusMap(result.getRecords());

            ListAbnormalOrdersForAdminData.Builder dataBuilder = ListAbnormalOrdersForAdminData.newBuilder()
                    .setTotal(String.valueOf(result.getTotal()))
                    .setPage(String.valueOf(result.getCurrent()))
                    .setPageSize(String.valueOf(result.getSize()));

            for (OrderEntity o : result.getRecords()) {
                ProviderPair pair = providerMap.getOrDefault(o.getOrderNo(), ProviderPair.EMPTY);
                dataBuilder.addRecords(AdminAbnormalOrderSummary.newBuilder()
                        .setOrderNo(o.getOrderNo() == null ? "" : o.getOrderNo())
                        .setBuyerId(o.getBuyerId() == null ? "" : String.valueOf(o.getBuyerId()))
                        .setStoreId(o.getStoreId() == null ? "" : String.valueOf(o.getStoreId()))
                        .setStatus(o.getStatus() == null ? "" : o.getStatus())
                        .setTotalActualAmount(o.getTotalActualAmount() == null ? "" : String.valueOf(o.getTotalActualAmount()))
                        .setPaymentMethod(o.getPaymentMethod() == null ? "" : o.getPaymentMethod())
                        .setShippingMethod(o.getShippingMethod() == null ? "" : o.getShippingMethod())
                        .setProviderStatus(pair.status() == null ? "" : pair.status())
                        .setProviderMessage(pair.message() == null ? "" : pair.message())
                        .setProviderSource(resolveProviderSource(o.getStatus()))
                        .setCreatedAt(ProtoConversionUtils.formatIso8601(o.getCreatedAt()))
                        .setUpdatedAt(ProtoConversionUtils.formatIso8601(o.getUpdatedAt()))
                        .build());
            }

            responseObserver.onNext(ListAbnormalOrdersForAdminResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(dataBuilder.build())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ListAbnormalOrdersForAdminResponse.newBuilder(),
                    e, "OrderGrpcService", "listAbnormalOrdersForAdmin",
                    GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getBuyerMerchantSummary(GetBuyerMerchantSummaryRequest request,
                                        StreamObserver<GetBuyerMerchantSummaryResponse> responseObserver) {
        try {
            var results = orderRepository.findBuyerMerchantSummary(request.getBuyerId());
            var builder = GetBuyerMerchantSummaryResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message());

            for (var r : results) {
                long lastOrderMs = r.getLastOrderTime() != null
                        ? DateTimeUtils.toEpochMillis(r.getLastOrderTime())
                        : 0L;
                builder.addData(BuyerMerchantSummaryItem.newBuilder()
                        .setStoreId(String.valueOf(r.getStoreId()))
                        .setTotalSpending(r.getTotalSpending() != null
                                ? r.getTotalSpending().toBigInteger().toString() : "0")
                        .setLastOrderTime(String.valueOf(lastOrderMs))
                        .setTotalRefund(r.getTotalRefund() != null
                                ? r.getTotalRefund().toBigInteger().toString() : "0")
                        .build());
            }
            responseObserver.onNext(builder.build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetBuyerMerchantSummaryResponse.newBuilder(), e, "OrderGrpcService", "getBuyerMerchantSummary", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getBuyerOrdersForSeller(GetBuyerOrdersForSellerRequest request,
                                        StreamObserver<GetBuyerOrdersForSellerResponse> responseObserver) {
        try {
            int page = ProtoConversionUtils.parseIntOrDefault(request.getPage(), 1);
            int size = ProtoConversionUtils.parseIntOrDefault(request.getSize(), 20);
            int offset = (page - 1) * size;

            long total = orderRepository.countBuyerOrdersForSeller(
                    request.getBuyerId(), request.getStoreId());
            var orders = orderRepository.findBuyerOrdersForSeller(
                    request.getBuyerId(), request.getStoreId(), size, offset);

            String cdnBaseUrl = getCdnBaseUrl();

            var builder = GetBuyerOrdersForSellerResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setTotal(String.valueOf(total))
                    .setPage(String.valueOf(page))
                    .setPageSize(String.valueOf(size));

            for (var o : orders) {
                String createTimeIso = o.getCreatedAt() != null
                        ? DateTimeUtils.formatIso8601(o.getCreatedAt())
                        : "";
                var recordBuilder = BuyerSellerOrderRecord.newBuilder()
                        .setOrderNo(o.getOrderNo())
                        .setCreateTime(createTimeIso)
                        .setActualAmount(o.getTotalActualAmount() != null
                                ? o.getTotalActualAmount().toBigInteger().toString() : "0")
                        .setDiscountAmount(o.getDiscountAmount() != null
                                ? o.getDiscountAmount().toBigInteger().toString() : "0")
                        .setShippingAddress(o.getShippingAddress() != null ? o.getShippingAddress() : "")
                        .setRecipientPhone(o.getRecipientPhone() != null ? o.getRecipientPhone() : "")
                        .setShippingFee(ProtoConversionUtils.formatAmount(o.getShippingFee()))
                        .setRefundAmount(ProtoConversionUtils.formatAmount(o.getRefundTotalAmount()));

                List<OrderItemEntity> items = orderService.getOrderItems(o.getOrderNo());
                recordBuilder.addAllItems(OrderProtoConverter.toItemDetails(items, cdnBaseUrl));

                builder.addRecords(recordBuilder.build());
            }
            responseObserver.onNext(builder.build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetBuyerOrdersForSellerResponse.newBuilder(), e, "OrderGrpcService", "getBuyerOrdersForSeller", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getSellerOrderStatusCounts(GetSellerOrderStatusCountsRequest request,
                                           StreamObserver<GetSellerOrderStatusCountsResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.SELLER);
            long storeId = request.getStoreId();
            long[] counts = orderService.getSellerOrderStatusCounts(storeId);
            responseObserver.onNext(GetSellerOrderStatusCountsResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setPendingShipmentCount(counts[0])
                    .setInProgressCount(counts[1])
                    .setCompletedCount(counts[2])
                    .setAftersalesCount(counts[3])
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetSellerOrderStatusCountsResponse.newBuilder(), e, "OrderGrpcService", "getSellerOrderStatusCounts", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getTopSellersByRevenue(GetTopSellersByRevenueRequest request,
                                       StreamObserver<GetTopSellersByRevenueResponse> responseObserver) {
        try {
            int days = request.getDays() > 0 ? request.getDays() : 30;
            int limit = request.getLimit() > 0 ? request.getLimit() : 10;

            var results = orderService.getTopSellersByRevenue(days, limit);
            var builder = GetTopSellersByRevenueResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message());

            for (var r : results) {
                builder.addSellers(SellerRevenue.newBuilder()
                        .setStoreId(ProtoConversionUtils.formatLong(r.getStoreId()))
                        .setTotalRevenue(r.getTotalRevenue() != null
                                ? r.getTotalRevenue().longValue() : 0L)
                        .setOrderCount(r.getOrderCount())
                        .build());
            }
            responseObserver.onNext(builder.build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetTopSellersByRevenueResponse.newBuilder(), e, "OrderGrpcService", "getTopSellersByRevenue", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    private static final int STORE_ORDER_STATS_MAX_DAYS = 90;
    private static final int STORE_ORDER_STATS_DEFAULT_PAGE_SIZE = 500;
    private static final int STORE_ORDER_STATS_MAX_PAGE_SIZE = 1000;

    private static long parseStoreOrderStatsCursor(String raw) {
        if (raw.isEmpty()) {
            return 0L;
        }
        try {
            long v = Long.parseLong(raw);
            return v < 0 ? -1L : v;
        } catch (NumberFormatException e) {
            return -1L;
        }
    }

    @Override
    public void listStoreOrderStats(ListStoreOrderStatsRequest request,
                                    StreamObserver<ListStoreOrderStatsResponse> responseObserver) {
        try {
            int days = request.getDays();
            int pageSize = request.getPageSize() == 0
                    ? STORE_ORDER_STATS_DEFAULT_PAGE_SIZE : request.getPageSize();
            long afterStoreId = parseStoreOrderStatsCursor(request.getAfterStoreId());
            if (days < 1 || days > STORE_ORDER_STATS_MAX_DAYS
                    || pageSize < 1 || pageSize > STORE_ORDER_STATS_MAX_PAGE_SIZE
                    || afterStoreId < 0) {
                responseObserver.onNext(ListStoreOrderStatsResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage(GrpcResponseCode.INVALID_PARAM.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            var page = orderService.listStoreOrderStats(days, afterStoreId, pageSize);
            var builder = ListStoreOrderStatsResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setNextAfterStoreId(page.nextAfterStoreId() == 0L
                            ? "" : ProtoConversionUtils.formatLong(page.nextAfterStoreId()));
            for (var r : page.rows()) {
                builder.addStats(StoreOrderStats.newBuilder()
                        .setStoreId(ProtoConversionUtils.formatLong(r.getStoreId()))
                        .setDistinctBuyers(r.getDistinctBuyers())
                        .setQualifyingOrders(r.getQualifyingOrders())
                        .setSellerCancelledOrders(r.getSellerCancelledOrders())
                        .build());
            }
            responseObserver.onNext(builder.build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, ListStoreOrderStatsResponse.newBuilder(), e, "OrderGrpcService", "listStoreOrderStats", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    private static final int STORE_PERIOD_STATS_MAX_WINDOWS = 4;
    private static final long STORE_PERIOD_STATS_MAX_WINDOW_MS = 90L * 24 * 60 * 60 * 1000;

    private static long parseEpochMillis(String raw) {
        try {
            long v = Long.parseLong(raw);
            return v > 0 ? v : -1L;
        } catch (NumberFormatException e) {
            return -1L;
        }
    }

    private static List<long[]> parseStatsWindows(List<StatsWindow> windows) {
        if (windows.isEmpty() || windows.size() > STORE_PERIOD_STATS_MAX_WINDOWS) {
            return null;
        }
        List<long[]> out = new ArrayList<>(windows.size());
        for (StatsWindow w : windows) {
            long start = parseEpochMillis(w.getStartTime());
            long end = parseEpochMillis(w.getEndTime());
            if (start < 0 || end < 0 || end <= start || end - start > STORE_PERIOD_STATS_MAX_WINDOW_MS) {
                return null;
            }
            out.add(new long[]{start, end});
        }
        return out;
    }

    @Override
    public void getStorePeriodOrderStats(GetStorePeriodOrderStatsRequest request,
                                         StreamObserver<GetStorePeriodOrderStatsResponse> responseObserver) {
        try {
            List<long[]> windows = request.getStoreId() > 0 ? parseStatsWindows(request.getWindowsList()) : null;
            if (windows == null) {
                responseObserver.onNext(GetStorePeriodOrderStatsResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage(GrpcResponseCode.INVALID_PARAM.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            var results = orderService.getStorePeriodOrderStats(request.getStoreId(), windows);
            var builder = GetStorePeriodOrderStatsResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message());
            for (var r : results) {
                builder.addWindows(StorePeriodOrderStats.newBuilder()
                        .setQualifyingOrders(ProtoConversionUtils.formatLong(r.getQualifyingOrders()))
                        .setDistinctBuyers(ProtoConversionUtils.formatLong(r.getDistinctBuyers()))
                        .setRevenue(ProtoConversionUtils.formatLong(r.getRevenue()))
                        .build());
            }
            responseObserver.onNext(builder.build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetStorePeriodOrderStatsResponse.newBuilder(), e, "OrderGrpcService", "getStorePeriodOrderStats", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getOrderForAfterSales(GetOrderForAfterSalesRequest request,
                                       StreamObserver<GetOrderForAfterSalesResponse> responseObserver) {
        try {
            String orderNo = request.getOrderNo();
            log.info("OrderGrpcService.getOrderForAfterSales.start", "查詢售後訂單資訊",
                    "order_no", orderNo);

            OrderEntity order = orderRepository.findByOrderNo(orderNo);
            if (order == null) {
                responseObserver.onNext(GetOrderForAfterSalesResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage(GrpcResponseCode.NOT_FOUND.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<OrderItemEntity> items = orderItemRepository.findByOrderNo(orderNo);
            String cdnBaseUrl = getCdnBaseUrl();

            responseObserver.onNext(GetOrderForAfterSalesResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(OrderProtoConverter.toAfterSalesView(order, items, cdnBaseUrl))
                    .build());
            responseObserver.onCompleted();

            log.info("OrderGrpcService.getOrderForAfterSales.done", "查詢售後訂單資訊完成",
                    "order_no", orderNo);
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetOrderForAfterSalesResponse.newBuilder(), e, "OrderGrpcService", "getOrderForAfterSales", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void cancelOrderInternal(CancelOrderInternalRequest request,
                                     StreamObserver<CancelOrderInternalResponse> responseObserver) {
        try {
            String orderNo = request.getOrderNo();
            String cancelReason = request.getCancelReason();
            String cancelRemark = request.getCancelRemark();
            String cancelByRole = request.getCancelByRole();

            log.info("OrderGrpcService.cancelOrderInternal.start", "售後內部取消訂單",
                    "order_no", orderNo);

            if (cancelReason != null && !cancelReason.isBlank()) {
                io.github.will413028.hawkr.common.utils.code.CodeMetaValidator.requireValidValue(
                        io.github.will413028.hawkr.common.utils.code.OrderCancelReason.class, cancelReason, "cancelReason");
            }
            io.github.will413028.hawkr.common.utils.code.CodeMetaValidator.requireValidValue(
                    io.github.will413028.hawkr.common.utils.code.OrderCancelByRole.class, cancelByRole, "cancelByRole");

            int updated = orderService.cancelOrderInternalInTx(orderNo, cancelReason, cancelRemark, cancelByRole);
            if (updated == 0) {
                responseObserver.onNext(CancelOrderInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_STATUS.code())
                        .setMessage(GrpcResponseCode.INVALID_STATUS.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            releaseCouponForOrder(orderNo);

            Long storeId = orderRepository.findStoreIdByOrderNo(orderNo);
            eventPublisher.emitSellerOrderUpdated(
                    storeId, orderNo, OrderEventPublisher.SRC_SYSTEM,
                    null, io.github.will413028.hawkr.common.utils.code.OrderStatus.CANCELLED.value());

            responseObserver.onNext(CancelOrderInternalResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("訂單取消成功")
                    .build());
            responseObserver.onCompleted();

            log.info("OrderGrpcService.cancelOrderInternal.done", "售後內部取消訂單完成",
                    "order_no", orderNo);
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CancelOrderInternalResponse.newBuilder(), e, "OrderGrpcService", "cancelOrderInternal", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void hasOrderBetween(io.github.will413028.hawkr.order.grpc.HasOrderBetweenRequest request,
                                 StreamObserver<io.github.will413028.hawkr.order.grpc.HasOrderBetweenResponse> responseObserver) {
        try {
            long buyerId = request.getBuyerId();
            long storeId = request.getStoreId();

            String latestOrderNo = orderRepository.findLatestRelatedOrderNoBetween(buyerId, storeId);

            responseObserver.onNext(io.github.will413028.hawkr.order.grpc.HasOrderBetweenResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setHasOrder(latestOrderNo != null)
                    .setLatestOrderNo(latestOrderNo != null ? latestOrderNo : "")
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, io.github.will413028.hawkr.order.grpc.HasOrderBetweenResponse.newBuilder(), e, "OrderGrpcService", "hasOrderBetween", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void getOrderInvoiceSnapshotInternal(GetOrderInvoiceSnapshotInternalRequest request,
                                               StreamObserver<GetOrderInvoiceSnapshotInternalResponse> responseObserver) {
        try {
            if (!GrpcAuthContext.isInternalCall()) {
                throw Status.PERMISSION_DENIED
                        .withDescription("GetOrderInvoiceSnapshotInternal 僅接受內部服務呼叫")
                        .asRuntimeException();
            }

            String orderNo = request.getOrderNo();
            OrderEntity order = orderRepository.findByOrderNo(orderNo);
            if (order == null) {
                log.warn("OrderGrpcService.getOrderInvoiceSnapshotInternal.orderNotFound",
                        "查無訂單", "order_no", orderNo);
                responseObserver.onNext(GetOrderInvoiceSnapshotInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage("查無此訂單: " + orderNo)
                        .build());
                responseObserver.onCompleted();
                return;
            }

            OrderInvoiceSnapshotEntity snapshot =
                    orderInvoiceSnapshotRepository.findLatestByOrderNo(orderNo);
            if (snapshot == null) {
                log.warn("OrderGrpcService.getOrderInvoiceSnapshotInternal.snapshotNotFound",
                        "訂單無發票快照（V12 之前建立的訂單）", "order_no", orderNo);
                responseObserver.onNext(GetOrderInvoiceSnapshotInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage("訂單無發票快照: " + orderNo)
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<OrderItemEntity> items = orderItemRepository.findByOrderNo(orderNo);

            OrderInvoiceSnapshotData.Builder data = OrderInvoiceSnapshotData.newBuilder()
                    .setOrderNo(orderNo)
                    .setSnapshotVersion(String.valueOf(snapshot.getSnapshotVersion()))
                    .setInvoiceKind(nullToEmpty(snapshot.getInvoiceKind()))
                    .setCarrierSelectionMode(nullToEmpty(snapshot.getCarrierSelectionMode()))
                    .setBuyerInvoicePreferenceId(snapshot.getBuyerInvoicePreferenceId() == null
                            ? "" : String.valueOf(snapshot.getBuyerInvoicePreferenceId()))
                    .setBuyerTaxId(nullToEmpty(snapshot.getBuyerTaxId()))
                    .setBuyerTitle(nullToEmpty(snapshot.getBuyerTitle()))
                    .setDonationCode(nullToEmpty(snapshot.getDonationCode()))
                    .setNotifyEmail(nullToEmpty(snapshot.getNotifyEmail()))
                    .setTotalOriginalAmount(amountStr(order.getTotalOriginalAmount()))
                    .setShippingFee(amountStr(order.getShippingFee()))
                    .setDiscountAmount(amountStr(order.getDiscountAmount()))
                    .setTotalActualAmount(amountStr(order.getTotalActualAmount()))
                    .setDiscountFunding("");

            for (OrderItemEntity item : items) {
                data.addItems(OrderInvoiceSnapshotItem.newBuilder()
                        .setOrderItemId(String.valueOf(item.getId()))
                        .setSkuId(item.getSkuId() == null ? "" : String.valueOf(item.getSkuId()))
                        .setProductName(nullToEmpty(item.getProductName()))
                        .setSkuName(nullToEmpty(item.getSkuName()))
                        .setQuantity(item.getQuantity() == null ? "0" : String.valueOf(item.getQuantity()))
                        .setUnitPrice(amountStr(item.getUnitPrice()))
                        .build());
            }

            responseObserver.onNext(GetOrderInvoiceSnapshotInternalResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(data.build())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    GetOrderInvoiceSnapshotInternalResponse.newBuilder(), e,
                    "OrderGrpcService", "getOrderInvoiceSnapshotInternal", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    @Override
    public void reviseOrderInvoiceSnapshotInternal(ReviseOrderInvoiceSnapshotInternalRequest request,
                                                   StreamObserver<ReviseOrderInvoiceSnapshotInternalResponse> responseObserver) {
        try {
            if (!GrpcAuthContext.isInternalCall()) {
                throw Status.PERMISSION_DENIED
                        .withDescription("ReviseOrderInvoiceSnapshotInternal 僅接受內部服務呼叫")
                        .asRuntimeException();
            }

            String orderNo = request.getOrderNo();
            String idempotencyKey = request.getIdempotencyKey();
            if (orderNo.isBlank() || idempotencyKey.isBlank()) {
                responseObserver.onNext(ReviseOrderInvoiceSnapshotInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("order_no 與 idempotency_key 皆為必填")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            OrderInvoiceSnapshotEntity replayed =
                    orderInvoiceSnapshotRepository.findByRevisionIdempotencyKey(orderNo, idempotencyKey);
            if (replayed != null) {
                log.info("OrderGrpcService.reviseOrderInvoiceSnapshotInternal.idempotentReplay",
                        "冪等重送，回既有版本 v" + replayed.getSnapshotVersion(), "order_no", orderNo);
                responseObserver.onNext(ReviseOrderInvoiceSnapshotInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.SUCCESS.code())
                        .setMessage("success")
                        .setSnapshotVersion(String.valueOf(replayed.getSnapshotVersion()))
                        .build());
                responseObserver.onCompleted();
                return;
            }

            OrderInvoiceSnapshotEntity latest =
                    orderInvoiceSnapshotRepository.findLatestByOrderNo(orderNo);
            if (latest == null) {
                log.warn("OrderGrpcService.reviseOrderInvoiceSnapshotInternal.snapshotNotFound",
                        "訂單無發票快照", "order_no", orderNo);
                responseObserver.onNext(ReviseOrderInvoiceSnapshotInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage("訂單無發票快照: " + orderNo)
                        .build());
                responseObserver.onCompleted();
                return;
            }

            String expected = request.getExpectedSnapshotVersion();
            if (!String.valueOf(latest.getSnapshotVersion()).equals(expected)) {
                log.warn("OrderGrpcService.reviseOrderInvoiceSnapshotInternal.versionConflict",
                        "版本不符：expected=" + expected + " actual=" + latest.getSnapshotVersion(),
                        "order_no", orderNo);
                responseObserver.onNext(ReviseOrderInvoiceSnapshotInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVOICE_SNAPSHOT_VERSION_CONFLICT.code())
                        .setMessage(GrpcResponseCode.INVOICE_SNAPSHOT_VERSION_CONFLICT.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            CodeMetaValidator.requireValidValue(InvoiceDocumentKind.class,
                    request.getInvoiceKind(), "invoiceKind");
            CodeMetaValidator.requireValidValue(InvoiceCarrierSelectionMode.class,
                    request.getCarrierSelectionMode(), "carrierSelectionMode");

            OrderInvoiceSnapshotEntity next = new OrderInvoiceSnapshotEntity();
            next.setId(TsidUtil.generate());
            next.setOrderNo(orderNo);
            next.setSnapshotVersion(latest.getSnapshotVersion() + 1);
            next.setInvoiceKind(request.getInvoiceKind());
            next.setCarrierSelectionMode(request.getCarrierSelectionMode());
            next.setBuyerInvoicePreferenceId(emptyToNullLong(request.getBuyerInvoicePreferenceId()));
            next.setBuyerTaxId(emptyToNull(request.getBuyerTaxId()));
            next.setBuyerTitle(emptyToNull(request.getBuyerTitle()));
            next.setDonationCode(emptyToNull(request.getDonationCode()));
            next.setNotifyEmail(latest.getNotifyEmail());
            next.setRevisionIdempotencyKey(idempotencyKey);

            try {
                orderInvoiceSnapshotRepository.insert(next);
            } catch (DuplicateKeyException e) {
                log.warn("OrderGrpcService.reviseOrderInvoiceSnapshotInternal.raced",
                        "並行更正撞唯一鍵 v" + next.getSnapshotVersion(), "order_no", orderNo);
                responseObserver.onNext(ReviseOrderInvoiceSnapshotInternalResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVOICE_SNAPSHOT_VERSION_CONFLICT.code())
                        .setMessage(GrpcResponseCode.INVOICE_SNAPSHOT_VERSION_CONFLICT.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            log.info("OrderGrpcService.reviseOrderInvoiceSnapshotInternal.revised",
                    "發票快照已更正為 v" + next.getSnapshotVersion(), "order_no", orderNo);
            responseObserver.onNext(ReviseOrderInvoiceSnapshotInternalResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("success")
                    .setSnapshotVersion(String.valueOf(next.getSnapshotVersion()))
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ReviseOrderInvoiceSnapshotInternalResponse.newBuilder(), e,
                    "OrderGrpcService", "reviseOrderInvoiceSnapshotInternal", GrpcResponseCode.INTERNAL_ERROR);
        }
    }

    private static String amountStr(Long v) {
        return v == null ? "0" : String.valueOf(v);
    }

    @Override
    public void retryGrant(io.github.will413028.hawkr.order.grpc.RetryGrantRequest request,
                            StreamObserver<io.github.will413028.hawkr.order.grpc.RetryGrantResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            String orderNo = request.getOrderNo();
            if (orderNo == null || orderNo.isBlank()) {
                responseObserver.onNext(io.github.will413028.hawkr.order.grpc.RetryGrantResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("order_no 為必填")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            io.github.will413028.hawkr.order.entity.GrantPaymentTaskEntity task =
                    grantPaymentTaskRepository.selectOne(
                            new com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper<
                                    io.github.will413028.hawkr.order.entity.GrantPaymentTaskEntity>()
                                    .eq(io.github.will413028.hawkr.order.entity.GrantPaymentTaskEntity::getOrderNo, orderNo)
                                    .last("LIMIT 1"));
            if (task == null) {
                responseObserver.onNext(io.github.will413028.hawkr.order.grpc.RetryGrantResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage("該訂單無撥款任務紀錄")
                        .build());
                responseObserver.onCompleted();
                return;
            }
            if ("DONE".equals(task.getStatus())) {
                responseObserver.onNext(io.github.will413028.hawkr.order.grpc.RetryGrantResponse.newBuilder()
                        .setCode(GrpcResponseCode.CONFLICT.code())
                        .setMessage("撥款任務已完成，不可重發")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            int previousRetryCount = task.getRetryCount() != null ? task.getRetryCount() : 0;
            int rows = grantPaymentTaskRepository.resetForRetry(orderNo);
            if (rows == 0) {
                responseObserver.onNext(io.github.will413028.hawkr.order.grpc.RetryGrantResponse.newBuilder()
                        .setCode(GrpcResponseCode.CONFLICT.code())
                        .setMessage("撥款任務非 FAILED / MANUAL_INTERVENTION 狀態，無需重發")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            log.info("OrderGrpcService.retryGrant.reset",
                    "Admin 重設撥款任務 orderNo=" + orderNo
                            + " operatorId=" + request.getOperatorId()
                            + " reason=" + request.getOperatorReason()
                            + " prevRetryCount=" + previousRetryCount);

            responseObserver.onNext(io.github.will413028.hawkr.order.grpc.RetryGrantResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(io.github.will413028.hawkr.order.grpc.RetryGrantData.newBuilder()
                            .setOrderNo(orderNo)
                            .setTaskStatus("PENDING")
                            .setPreviousRetryCount(String.valueOf(previousRetryCount))
                            .build())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    io.github.will413028.hawkr.order.grpc.RetryGrantResponse.newBuilder(),
                    e, "OrderGrpcService", "retryGrant", GrpcResponseCode.INTERNAL_ERROR);
        }
    }
}
