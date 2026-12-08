package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.utils.code.CollectionModel;
import java.util.UUID;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.ShippingTemperature;
import io.github.will413028.hawkr.common.utils.code.CartItemUnavailableReason;
import io.github.will413028.hawkr.common.utils.code.helper.ProductPurchasabilityRules;
import io.github.will413028.hawkr.common.utils.proto.ProtoConversionUtils;
import io.github.will413028.hawkr.common.utils.validation.InputValidator;
import io.github.will413028.hawkr.coupon.grpc.CouponValidateResult;
import io.grpc.StatusRuntimeException;
import io.github.will413028.hawkr.order.checkout.CheckoutValidator.*;
import io.github.will413028.hawkr.order.checkout.client.CheckoutCouponGrpcClient;
import io.github.will413028.hawkr.order.service.CouponReleaseService;
import io.github.will413028.hawkr.common.grpc.PrincipalResolution;
import io.github.will413028.hawkr.common.grpc.UnresolvedPrincipalException;
import io.github.will413028.hawkr.order.checkout.client.SellerGrpcClient;
import io.github.will413028.hawkr.order.grpc.*;
import io.github.will413028.hawkr.order.grpc.client.BuyerGrpcClient;
import io.github.will413028.hawkr.common.utils.code.InvoiceCarrierType;
import io.github.will413028.hawkr.invoice.grpc.InvoiceAmountBreakdown;
import io.github.will413028.hawkr.invoice.grpc.ResolveOrderInvoiceModeInternalData;
import io.github.will413028.hawkr.invoice.grpc.ResolveOrderInvoiceModeInternalRequest;
import io.github.will413028.hawkr.invoice.grpc.ResolveOrderInvoiceModeInternalResponse;
import io.github.will413028.hawkr.invoice.grpc.InvoiceInputSpec;
import io.github.will413028.hawkr.invoice.grpc.ValidateOrderInvoiceInputInternalRequest;
import io.github.will413028.hawkr.invoice.grpc.ValidateOrderInvoiceInputInternalResponse;
import io.github.will413028.hawkr.order.grpc.client.InvoiceGrpcClient;
import io.github.will413028.hawkr.order.grpc.client.ProductGrpcClient;
import io.github.will413028.hawkr.order.exception.CheckoutExpiredException;
import io.github.will413028.hawkr.order.exception.CheckoutPriceChangedException;
import io.github.will413028.hawkr.order.exception.UnavailableItemsException;
import io.github.will413028.hawkr.order.mq.PaymentEventHandler;
import io.github.will413028.hawkr.order.service.OrderService;
import io.github.will413028.hawkr.order.util.ColumnWidth;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.product.grpc.BatchGetProductForCheckoutResponse;
import io.github.will413028.hawkr.product.grpc.GetProductResponse;
import io.github.will413028.hawkr.product.grpc.ProductForCheckoutInfo;
import io.github.will413028.hawkr.product.grpc.ProductDetail;
import io.github.will413028.hawkr.product.grpc.ProductSku;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.time.Duration;
import java.util.*;
import java.util.stream.Collectors;

@Service
public class CheckoutService {
    private static final ObsLogger log = ObsLogger.forClass(CheckoutService.class);

    private static final String CHECKOUT_KEY_PREFIX = "checkout:";
    private static final Duration CHECKOUT_TTL = Duration.ofMinutes(30);
    private static final ObjectMapper objectMapper = new ObjectMapper();

    private final ProductGrpcClient productGrpcClient;
    private final SellerGrpcClient sellerGrpcClient;
    private final BuyerGrpcClient buyerGrpcClient;
    private final CheckoutCouponGrpcClient couponGrpcClient;
    private final CouponReleaseService couponReleaseService;
    private final PaymentEventHandler paymentEventHandler;
    private final InvoiceGrpcClient invoiceGrpcClient;
    private final CheckoutValidator checkoutValidator;
    private final OrderService orderService;
    private final OrderPolicyResolver orderPolicyResolver;
    private final StringRedisTemplate redisTemplate;

    public CheckoutService(ProductGrpcClient productGrpcClient,
                           SellerGrpcClient sellerGrpcClient,
                           BuyerGrpcClient buyerGrpcClient,
                           CheckoutCouponGrpcClient couponGrpcClient,
                           InvoiceGrpcClient invoiceGrpcClient,
                           CheckoutValidator checkoutValidator,
                           OrderService orderService,
                           OrderPolicyResolver orderPolicyResolver,
                           StringRedisTemplate redisTemplate,
                           CouponReleaseService couponReleaseService,
                           PaymentEventHandler paymentEventHandler) {
        this.productGrpcClient = productGrpcClient;
        this.sellerGrpcClient = sellerGrpcClient;
        this.buyerGrpcClient = buyerGrpcClient;
        this.couponGrpcClient = couponGrpcClient;
        this.invoiceGrpcClient = invoiceGrpcClient;
        this.checkoutValidator = checkoutValidator;
        this.orderService = orderService;
        this.orderPolicyResolver = orderPolicyResolver;
        this.redisTemplate = redisTemplate;
        this.couponReleaseService = couponReleaseService;
        this.paymentEventHandler = paymentEventHandler;
    }

    private void enforceNoSelfPurchase(long buyerId, List<ResolvedItem> resolved) {
        enforceNoSelfPurchaseForTest(buyerId, resolved);
    }

    void enforceNoSelfPurchaseForTest(long buyerId, List<ResolvedItem> resolved) {
        List<Long> storeIds = resolved.stream()
                .map(ResolvedItem::storeId)
                .distinct()
                .toList();
        PrincipalResolution sellerResolution;
        PrincipalResolution buyerResolution;
        try {
            sellerResolution = sellerGrpcClient.resolvePrincipals(storeIds);
            buyerResolution = buyerGrpcClient.resolvePrincipals(List.of(buyerId));
        } catch (StatusRuntimeException e) {
            log.error("CheckoutService.enforceNoSelfPurchase.resolvePrincipalsFail",
                    "Seller / Buyer Service principal 解析失敗", e);
            throw new OrderBusinessException(GrpcResponseCode.SERVICE_UNAVAILABLE);
        }
        Map<Long, Long> storePrincipals;
        long buyerPrincipal;
        try {
            storePrincipals = sellerResolution.requireAllResolved(storeIds, "store_id");
            buyerPrincipal = buyerResolution.requireResolved(buyerId, "buyer_id");
        } catch (UnresolvedPrincipalException e) {
            log.warn("CheckoutService.enforceNoSelfPurchase.principalUnresolved",
                    "store_id / buyer_id 查無在架身分，自買防護無法評估，fail-closed 拒絕結帳："
                            + e.getMessage());
            throw new OrderBusinessException(GrpcResponseCode.SKU_NOT_FOUND);
        }
        boolean hasSelfOwned = resolved.stream()
                .anyMatch(item -> buyerPrincipal == storePrincipals.get(item.storeId()));
        if (hasSelfOwned) {
            throw new OrderBusinessException(GrpcResponseCode.SELF_PURCHASE_NOT_ALLOWED);
        }
    }

    public CheckoutValidateData validate(long buyerId, List<CheckoutItem> items) {
        log.info("CheckoutService.validate.start", "即時驗證");

        ResolveResult resolveResult;
        try {
            resolveResult = resolveItems(items);
        } catch (Exception e) {
            log.warn("CheckoutService.validate.resolveItems.failed", "商品解析失敗: " + e.getMessage());
            return CheckoutValidateData.newBuilder()
                    .setValid(false)
                    .addErrors(CheckoutValidationError.newBuilder()
                            .setErrorCode("INVALID_ITEM")
                            .setErrorMessage(e.getMessage())
                            .build())
                    .build();
        }
        List<ResolvedItem> resolved = resolveResult.resolved();
        List<UnavailableItemInfo> unavailable = resolveResult.unavailable();

        if (resolved.isEmpty()) {
            return CheckoutValidateData.newBuilder()
                    .setValid(false)
                    .addAllUnavailableItems(toProtoUnavailable(unavailable))
                    .build();
        }

        enforceNoSelfPurchase(buyerId, resolved);

        ValidationResult result = checkoutValidator.validate(resolved);

        long storeId = resolved.get(0).storeId();

        requireSellerAcceptingOrders(sellerGrpcClient.getSellerMeta(storeId));

        boolean valid = result.valid() && unavailable.isEmpty();
        CheckoutValidateData.Builder builder = CheckoutValidateData.newBuilder()
                .setValid(valid)
                .addAllDeliveryTempIntersection(result.deliveryTempIntersection())
                .addAllUnavailableItems(toProtoUnavailable(unavailable));

        for (ValidationError err : result.errors()) {
            builder.addErrors(CheckoutValidationError.newBuilder()
                    .setErrorCode(err.errorCode())
                    .setErrorMessage(err.errorMessage())
                    .build());
        }

        log.info("CheckoutService.validate.done",
                "即時驗證完成 valid=" + valid + " unavailableCount=" + unavailable.size());
        return builder.build();
    }

    private static List<UnavailableItem> toProtoUnavailable(List<UnavailableItemInfo> infos) {
        List<UnavailableItem> out = new ArrayList<>(infos.size());
        for (UnavailableItemInfo u : infos) {
            out.add(UnavailableItem.newBuilder()
                    .setSkuId(u.skuId())
                    .setSkuName(u.skuName())
                    .setReason(u.reason())
                    .setRequestedQty(u.requestedQty())
                    .setAvailableQty(u.availableQty())
                    .build());
        }
        return out;
    }

    public CheckoutPreviewData preview(List<CheckoutItem> items,
                                        String deliveryTempCode,
                                        String couponTemplateId, long buyerId,
                                        boolean consolidated) {
        ResolveResult resolveResult = resolveItems(items);
        List<ResolvedItem> resolved = resolveResult.resolved();
        List<UnavailableItemInfo> unavailable = resolveResult.unavailable();
        if (resolved.isEmpty() || !unavailable.isEmpty()) {
            throw new UnavailableItemsException(unavailable);
        }
        enforceNoSelfPurchase(buyerId, resolved);

        long storeId = resolved.get(0).storeId();
        SellerMeta sellerMeta = sellerGrpcClient.getSellerMeta(storeId);
        requireSellerAcceptingOrders(sellerMeta);
        if (deliveryTempCode == null || deliveryTempCode.isEmpty()) {
            throw new IllegalArgumentException("配送溫層不可為空");
        }
        ShippingTemperature temp = ShippingTemperature.fromValue(deliveryTempCode);
        ValidationResult validationResult = checkoutValidator.validate(resolved);
        if (!validationResult.valid() || !validationResult.deliveryTempIntersection().contains(temp.value())) {
            String message = validationResult.errors().stream()
                    .map(ValidationError::errorMessage)
                    .collect(Collectors.joining("; "));
            if (message.isEmpty()) message = "商品的配送溫層不相容，無法合併配送";
            throw new OrderBusinessException(GrpcResponseCode.CHECKOUT_VALIDATION_FAILED, message);
        }

        long orderSubtotal = calcSubtotal(resolved);
        long discountAmount = 0;
        if (couponTemplateId != null && !couponTemplateId.isEmpty()) {
            CouponValidateResult couponResult = couponGrpcClient.validateCoupon(
                    couponTemplateId, buyerId, storeId, orderSubtotal);
            discountAmount = InputValidator.requireNonNegativeAmount(couponResult.getDiscountAmount(), "折扣金額");
        }

        String checkoutId = UUID.randomUUID().toString();
        Map<UUID, Long> shareDiscountBySku = allocateShareDiscount(resolved, discountAmount);
        long shippingFee = OrderConstants.CHECKOUT_SHIPPING_FEE;
        List<CheckoutItemPreview> itemPreviews = resolved.stream()
                .map(r -> {
                    long subtotal = r.unitPrice() * r.quantity();
                    long itemDiscount = shareDiscountBySku.getOrDefault(r.skuId(), 0L);
                    String salePrice = r.unitPrice() < r.listPrice() ? String.valueOf(r.unitPrice()) : "";
                    return CheckoutItemPreview.newBuilder()
                            .setSkuId(r.skuId().toString())
                            .setProductId(r.productId().toString())
                            .setSkuName(r.skuName())
                            .setQuantity(String.valueOf(r.quantity()))
                            .setPrice(String.valueOf(r.unitPrice()))
                            .setSubtotal(String.valueOf(subtotal))
                            .setStockQty(String.valueOf(r.stockQty()))
                            .setTemperature(r.inferredTemperature())
                            .setListPrice(String.valueOf(r.listPrice()))
                            .setSalePrice(salePrice)
                            .setShareDiscount(String.valueOf(itemDiscount))
                            .setActualPayAmount(String.valueOf(subtotal - itemDiscount))
                            .build();
                })
                .toList();

        OrderGroupPreview group = OrderGroupPreview.newBuilder()
                .setGroupIndex("0")
                .setStoreId(String.valueOf(storeId))
                .setSellerName(sellerMeta.getSellerName())
                .setStoreCode(sellerMeta.getStoreCode())
                .setDeliveryTemp(temp.value())
                .setShippingFee(String.valueOf(shippingFee))
                .addAllItems(itemPreviews)
                .setSubtotalOriginalAmount(String.valueOf(orderSubtotal))
                .setDiscountAmount(String.valueOf(discountAmount))
                .build();

        long totalActualAmount = Math.max(0, orderSubtotal + shippingFee - discountAmount);
        OrderPolicySnapshot policySnapshot = orderPolicyResolver.resolve();
        requireSupportedCollectionModel(policySnapshot);
        String snapshotJson = buildPriceSnapshot(orderSubtotal, shippingFee, discountAmount,
                totalActualAmount, policySnapshot);
        redisTemplate.opsForValue().set(CHECKOUT_KEY_PREFIX + checkoutId, snapshotJson, CHECKOUT_TTL);

        CheckoutPreviewData.Builder out = CheckoutPreviewData.newBuilder()
                .setCheckoutId(checkoutId)
                .addOrderGroups(group)
                .setTotalOriginalAmount(String.valueOf(orderSubtotal))
                .setTotalShippingFee(String.valueOf(shippingFee))
                .setTotalDiscount(String.valueOf(discountAmount))
                .setTotalActualAmount(String.valueOf(totalActualAmount));
        CheckoutInvoicePreview invoicePreview = resolveInvoicePreview(
                storeId, buyerId, checkoutId, orderSubtotal, shippingFee, discountAmount);
        if (invoicePreview != null) out.setInvoice(invoicePreview);
        return out.build();
    }

    private void requireSupportedCollectionModel(OrderPolicySnapshot policy) {
        String model = policy.collectionModel();
        if (model == null || model.isBlank()) {
            throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
        }
        if (CollectionModel.SELLER_MERCHANT.value().equals(model)) {
            return;
        }
        if (CollectionModel.PLATFORM_AGENT_MERCHANT.value().equals(model)) {
            throw new OrderBusinessException(GrpcResponseCode.PLATFORM_COLLECTION_NOT_CONFIGURED);
        }
        throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
    }

    public CheckoutConfirmData confirm(CheckoutConfirmRequest request) {
        log.info("CheckoutService.confirm.start", "確認結帳",
                "checkoutId", request.getCheckoutId());

        String snapshotJson = redisTemplate.opsForValue().getAndDelete(CHECKOUT_KEY_PREFIX + request.getCheckoutId());
        if (snapshotJson == null || snapshotJson.isEmpty()) {
            throw new CheckoutExpiredException();
        }

        OrderPolicySnapshot policySnapshot = extractPolicySnapshot(snapshotJson);

        long buyerId = request.getBuyerId();
        List<CheckoutItem> items = request.getItemsList();
        ResolveResult resolveResult = resolveItems(items);
        List<ResolvedItem> resolved = resolveResult.resolved();
        List<UnavailableItemInfo> unavailable = resolveResult.unavailable();

        if (resolved.isEmpty()) {
            throw new UnavailableItemsException(unavailable);
        }
        enforceNoSelfPurchase(buyerId, resolved);
        if (!unavailable.isEmpty()) {
            throw new UnavailableItemsException(unavailable);
        }

        long storeId = resolved.get(0).storeId();

        String deliveryTempCode = request.getDeliveryTemp();
        InputValidator.requireNotEmpty(deliveryTempCode, "配送溫層");
        InputValidator.requireNotEmpty(request.getRecipientName(), "收件人姓名");
        ColumnWidth.requireWithin(request.getRecipientName(), ColumnWidth.RECIPIENT_NAME, "收件人姓名");
        InputValidator.requireMobile(request.getRecipientPhone(), "收件人電話");
        InputValidator.requireAddress(request.getShippingAddress(), "收件地址");
        ColumnWidth.requireWithin(request.getShippingAddress(), ColumnWidth.SHIPPING_ADDRESS, "收件地址");

        SellerMeta sellerMeta = sellerGrpcClient.getSellerMeta(storeId);

        requireSellerAcceptingOrders(sellerMeta);

        ShippingTemperature temp = ShippingTemperature.fromValue(deliveryTempCode);

        ValidationResult validationResult = checkoutValidator.validate(resolved);
        if (!validationResult.valid() || !validationResult.deliveryTempIntersection().contains(temp.value())) {
            String msg = validationResult.errors().stream()
                    .map(ValidationError::errorMessage)
                    .collect(Collectors.joining("; "));
            if (msg.isEmpty()) msg = "商品的配送溫層不相容，無法合併配送";
            throw new OrderBusinessException(GrpcResponseCode.CHECKOUT_VALIDATION_FAILED, msg);
        }

        long orderSubtotal = calcSubtotal(resolved);
        long discountAmount = 0;
        String couponTemplateId = request.getCouponTemplateId();
        if (couponTemplateId != null && !couponTemplateId.isEmpty()) {
            CouponValidateResult couponResult = couponGrpcClient.validateCoupon(
                    couponTemplateId, buyerId, storeId, orderSubtotal);
            discountAmount = InputValidator.requireNonNegativeAmount(couponResult.getDiscountAmount(), "折扣金額");
        }

        Map<UUID, Long> shareDiscountBySku = allocateShareDiscount(resolved, discountAmount);
        long shippingFee = OrderConstants.CHECKOUT_SHIPPING_FEE;

        long totalActualAmount = Math.max(0, orderSubtotal + shippingFee - discountAmount);

        if (totalActualAmount > OrderAmountLimit.ORDER_MAX_AMOUNT) {
            log.warn("CheckoutService.confirm.amountExceedsLimit",
                    "訂單金額超出上限 amount=" + totalActualAmount
                            + " limit=" + OrderAmountLimit.ORDER_MAX_AMOUNT
                            + " buyer=" + buyerId);
            throw new OrderBusinessException(
                    GrpcResponseCode.ORDER_AMOUNT_EXCEEDS_LIMIT,
                    totalActualAmount,
                    OrderAmountLimit.ORDER_MAX_AMOUNT);
        }

        comparePriceSnapshot(snapshotJson, orderSubtotal, discountAmount, totalActualAmount);

        List<OrderService.CreateOrderItemParam> orderItems = resolved.stream()
                .map(r -> OrderService.CreateOrderItemParam.catalog(
                        r.skuId(), r.skuName(), r.quantity(), r.unitPrice(), r.listPrice(),
                        shareDiscountBySku.getOrDefault(r.skuId(), 0L),
                        r.imageObjectKey(),
                        r.productId(), r.productName()))
                .toList();

        requireSupportedCollectionModel(policySnapshot);
        String orderMerId = "";

        validateInvoiceInputOrThrow(request, buyerId, storeId,
                orderSubtotal, shippingFee, discountAmount, totalActualAmount);

        InvoiceIntakeResolver.Snapshot invoiceSnapshot =
                InvoiceIntakeResolver.resolve(request.getInvoice(), request.hasInvoice());

        OrderService.CreateOrderParams params = new OrderService.CreateOrderParams(
                buyerId, storeId, orderItems,
                orderSubtotal, totalActualAmount,
                request.getCheckoutId(),
                temp.value(), shippingFee,
                request.getRecipientName(), request.getRecipientPhone(),
                request.getShippingAddress(), request.getShippingNote(),
                request.getOrderRemark(),
                orderMerId,
                discountAmount,
                invoiceSnapshot,
                policySnapshot
        );

        String orderNo = orderService.createOrderFromCheckout(params);

        if (couponTemplateId != null && !couponTemplateId.isEmpty()) {
            try {
                String instanceId = couponGrpcClient.reserveCoupon(couponTemplateId, buyerId, orderNo, storeId, orderSubtotal);
                orderService.updateCouponInstanceId(orderNo, instanceId);
            } catch (Exception e) {
                log.error("CheckoutService.confirm.reserveCoupon.failed", "優惠券鎖定失敗，取消訂單", e);
                try {
                    orderService.cancelOrder(buyerId, orderNo);
                    orderService.releaseStockAfterCancel(orderNo);
                } catch (Exception compensateErr) {
                    log.error("CheckoutService.confirm.compensate.failed", "補償操作失敗", compensateErr);
                }
                couponReleaseService.releaseWithLateLockRecheck(orderNo);
                throw new OrderBusinessException(GrpcResponseCode.COUPON_LOCK_FAILED, e.getMessage());
            }
        }

        if (totalActualAmount == 0) {
            paymentEventHandler.completeZeroAmountOrder(orderNo);
        }

        log.info("CheckoutService.confirm.done", "確認結帳完成",
                "orderNo", orderNo);
        return CheckoutConfirmData.newBuilder()
                .setCheckoutId(request.getCheckoutId())
                .addOrderNos(orderNo)
                .setTotalPayAmount(String.valueOf(totalActualAmount))
                .build();
    }

    private ResolveResult resolveItems(List<CheckoutItem> checkoutItems) {
        List<String> skuIds = checkoutItems.stream().map(CheckoutItem::getSkuId).toList();
        BatchGetProductForCheckoutResponse batchResp = productGrpcClient.batchGetProductForCheckout(skuIds);
        Map<String, ProductForCheckoutInfo> infoMap = batchResp.getDataMap();

        List<ResolvedItem> resolved = new ArrayList<>();
        List<UnavailableItemInfo> unavailable = new ArrayList<>();

        for (CheckoutItem item : checkoutItems) {
            UUID skuId = ProtoConversionUtils.parseUuidOrNull(item.getSkuId());
            ProductForCheckoutInfo info = skuId == null ? null : infoMap.get(skuId.toString());

            Integer requestedQtyOrNull = parseIntPositive(item.getQuantity());
            if (requestedQtyOrNull == null) {
                unavailable.add(new UnavailableItemInfo(
                        item.getSkuId(),
                        info != null && info.getSkuName() != null ? info.getSkuName() : "",
                        CartItemUnavailableReason.LOOKUP_FAILED.value(),
                        item.getQuantity() != null ? item.getQuantity() : "",
                        ""));
                continue;
            }
            int requestedQty = requestedQtyOrNull;

            if (info == null) {
                ProductPurchasabilityRules.Purchasability lf = ProductPurchasabilityRules.lookupFailed();
                unavailable.add(new UnavailableItemInfo(
                        item.getSkuId(), "", lf.reason(),
                        String.valueOf(requestedQty), ""));
                continue;
            }

            long stockQty = info.getStockQty().isEmpty() ? 0L : Long.parseLong(info.getStockQty());
            ProductPurchasabilityRules.Purchasability p =
                    ProductPurchasabilityRules.evaluate(info.getIsActive(), stockQty, requestedQty);
            if (!p.purchasable()) {
                unavailable.add(new UnavailableItemInfo(
                        item.getSkuId(),
                        info.getSkuName() != null ? info.getSkuName() : "",
                        p.reason(),
                        String.valueOf(requestedQty),
                        switch (p.reason()) {
                            case "INSUFFICIENT_STOCK" -> String.valueOf(stockQty);
                            case "OUT_OF_STOCK" -> "0";
                            default -> "";
                        }));
                continue;
            }

            List<SkuShippingOption> options = info.getShippingMethodsList().stream()
                    .map(sm -> new SkuShippingOption(sm.getTemperature()))
                    .toList();

            long listPrice = InputValidator.requirePositiveAmount(info.getListPrice(), "商品原價");
            long unitPrice = info.getSalePrice().isEmpty()
                    ? listPrice
                    : InputValidator.requirePositiveAmount(info.getSalePrice(), "商品特價");

            resolved.add(new ResolvedItem(
                    skuId,
                    info.getSkuName() != null ? info.getSkuName() : "",
                    requestedQty,
                    unitPrice,
                    listPrice,
                    stockQty,
                    Long.parseLong(info.getStoreId()),
                    ProtoConversionUtils.parseUuidRequired(info.getProductId(), "product_id"),
                    info.getProductName() != null ? info.getProductName() : "",
                    options,
                    info.getImageObjectKey() != null ? info.getImageObjectKey() : "",
                    info.getIsActive()
            ));
        }
        return new ResolveResult(resolved, unavailable);
    }

    private void requireSellerAcceptingOrders(SellerMeta sellerMeta) {
        if (!sellerMeta.getCanAcceptOrders()) {
            throw new OrderBusinessException(GrpcResponseCode.SELLER_SUSPENDED_PRODUCT_UNAVAILABLE);
        }
    }

    void requireSellerAcceptingOrdersForTest(SellerMeta sellerMeta) {
        requireSellerAcceptingOrders(sellerMeta);
    }

    void requireSellerAcceptingOrdersByStoreIdForTest(long storeId) {
        requireSellerAcceptingOrders(sellerGrpcClient.getSellerMeta(storeId));
    }

    private long calcSubtotal(List<ResolvedItem> items) {
        return items.stream().mapToLong(i -> i.unitPrice() * i.quantity()).sum();
    }

    private static Integer parseIntPositive(String value) {
        if (value == null || value.isEmpty()) return null;
        try {
            int n = Integer.parseInt(value);
            return n > 0 ? n : null;
        } catch (NumberFormatException e) {
            return null;
        }
    }

    private int parseIntSafe(String value) {
        if (value == null || value.isEmpty()) return 0;
        try {
            return (int) Math.round(Double.parseDouble(value));
        } catch (NumberFormatException e) {
            return 0;
        }
    }

    private OrderPolicySnapshot extractPolicySnapshot(String snapshotJson) {
        if (snapshotJson == null || snapshotJson.isEmpty() || "1".equals(snapshotJson)) {
            throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
        }
        JsonNode policy;
        try {
            policy = objectMapper.readTree(snapshotJson).path("policy");
        } catch (Exception e) {
            log.warn("CheckoutService.extractPolicySnapshot.failed",
                    "政策快照解析失敗，結帳中止", "error", e.getMessage());
            throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
        }
        if (policy.isMissingNode() || !policy.isObject()) {
            log.warn("CheckoutService.extractPolicySnapshot.missing",
                    "快照缺少政策欄位，結帳中止（請重新結帳）");
            throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
        }
        String commerceModel = requiredText(policy, "commerceModel");
        String collectionModel = requiredText(policy, "collectionModel");
        String fulfillmentMode = requiredText(policy, "fulfillmentMode");
        String invoiceModel = requiredText(policy, "invoiceModel");
        String policyVersion = requiredText(policy, "policyVersion");
        return new OrderPolicySnapshot(commerceModel, collectionModel, fulfillmentMode,
                invoiceModel, policyVersion);
    }

    private String requiredText(JsonNode node, String field) {
        String v = node.path(field).asText("");
        if (v.isBlank()) {
            log.warn("CheckoutService.extractPolicySnapshot.blankField",
                    "政策快照欄位為空，結帳中止", "field", field);
            throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
        }
        return v;
    }

    private static String emptyToNull(String v) {
        return (v == null || v.isBlank()) ? null : v;
    }

    String buildPriceSnapshot(long subtotal, long shippingFee, long discount, long totalAmount,
                                       OrderPolicySnapshot policy) {
        try {
            Map<String, Object> snapshot = new LinkedHashMap<>();
            snapshot.put("subtotal", subtotal);
            snapshot.put("shippingFee", shippingFee);
            snapshot.put("discount", discount);
            snapshot.put("totalAmount", totalAmount);
            Map<String, Object> policyMap = new LinkedHashMap<>();
            policyMap.put("commerceModel", policy.commerceModel());
            policyMap.put("collectionModel", policy.collectionModel());
            policyMap.put("fulfillmentMode", policy.fulfillmentMode());
            policyMap.put("invoiceModel", policy.invoiceModel());
            policyMap.put("policyVersion", policy.policyVersion());
            snapshot.put("policy", policyMap);
            return objectMapper.writeValueAsString(snapshot);
        } catch (Exception e) {
            log.error("CheckoutService.buildPriceSnapshot.failed", "金額快照序列化失敗", e);
            throw new OrderBusinessException(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN);
        }
    }

    private void validateInvoiceInputOrThrow(CheckoutConfirmRequest request,
                                             long buyerId, long storeId,
                                             long orderSubtotal, long shippingFee,
                                             long discountAmount, long invoiceAmount) {
        ValidateOrderInvoiceInputInternalRequest.Builder req =
                ValidateOrderInvoiceInputInternalRequest.newBuilder()
                        .setStoreId(String.valueOf(storeId))
                        .setBuyerId(String.valueOf(buyerId))
                        .setOrderNo("")
                        .setAmount(InvoiceAmountBreakdown.newBuilder()
                                .setProductAmount(String.valueOf(orderSubtotal))
                                .setShippingAmount(String.valueOf(shippingFee))
                                .setDiscountAmount(String.valueOf(discountAmount))
                                .setInvoiceAmount(String.valueOf(invoiceAmount))
                                .build());
        if (request.hasInvoice()) {
            req.setInvoice(toInvoiceInputSpec(request.getInvoice()));
        }

        ValidateOrderInvoiceInputInternalResponse resp =
                invoiceGrpcClient.validateOrderInvoiceInput(req.build());
        if (resp == null) {
            return;
        }
        if (resp.getCode() == 0) {
            return;
        }
        GrpcResponseCode code = GrpcResponseCode.fromCode(resp.getCode());
        if (code == null) {
            throw new OrderBusinessException(GrpcResponseCode.SERVICE_UNAVAILABLE);
        }
        throw new OrderBusinessException(code);
    }

    private static InvoiceInputSpec toInvoiceInputSpec(CheckoutInvoiceRequest in) {
        InvoiceInputSpec.Builder out = InvoiceInputSpec.newBuilder()
                .setProfileId(in.getProfileId())
                .setBuyerTaxId(in.getBuyerTaxId())
                .setBuyerName(in.getBuyerTitle())
                .setEmail(in.getNotifyEmail());
        if (!in.getDonationCode().isBlank()) {
            out.setCarrierType(InvoiceCarrierType.DONATION.value())
               .setValue(in.getDonationCode());
        } else if (!in.getBuyerTaxId().isBlank()) {
            out.setCarrierType(InvoiceCarrierType.TAX_ID.value());
        }
        return out.build();
    }

    private CheckoutInvoicePreview resolveInvoicePreview(long storeId, long buyerId, String checkoutId,
                                                         long productAmount, long shippingAmount,
                                                         long discountAmount) {
        ResolveOrderInvoiceModeInternalResponse resp = invoiceGrpcClient.resolveOrderInvoiceMode(
                ResolveOrderInvoiceModeInternalRequest.newBuilder()
                        .setStoreId(String.valueOf(storeId))
                        .setBuyerId(String.valueOf(buyerId))
                        .setProductAmount(String.valueOf(productAmount))
                        .setShippingAmount(String.valueOf(shippingAmount))
                        .setDiscountAmount(String.valueOf(discountAmount))
                        .setCheckoutId(checkoutId)
                        .build());
        if (resp == null || resp.getCode() != 0 || !resp.hasData()) {
            return null;
        }
        ResolveOrderInvoiceModeInternalData d = resp.getData();
        CheckoutInvoicePreview.Builder b = CheckoutInvoicePreview.newBuilder()
                .setInvoiceMode(d.getInvoiceMode())
                .setSnapshotVersion("1")
                .setPreviewExpiresAt(d.getPreviewExpiresAt());
        if (d.hasAmount()) {
            b.setAmount(CheckoutInvoiceAmount.newBuilder()
                    .setProductAmount(d.getAmount().getProductAmount())
                    .setShippingAmount(d.getAmount().getShippingAmount())
                    .setDiscountAmount(d.getAmount().getDiscountAmount())
                    .setInvoiceAmount(d.getAmount().getInvoiceAmount())
                    .setTaxCategory(d.getAmount().getTaxCategory()));
        }
        if (d.hasDisclosure()) {
            b.setDisclosure(CheckoutInvoiceDisclosure.newBuilder()
                    .setRequired(d.getDisclosure().getRequired())
                    .setTermsVersion(d.getDisclosure().getTermsVersion())
                    .setTitle(d.getDisclosure().getTitle())
                    .setBody(d.getDisclosure().getBody()));
        }
        if (d.hasDefaultProfile() && !d.getDefaultProfile().getProfileId().isBlank()) {
            b.setDefaultProfile(CheckoutInvoiceProfile.newBuilder()
                    .setProfileId(d.getDefaultProfile().getProfileId())
                    .setCarrierType(d.getDefaultProfile().getCarrierType())
                    .setDisplayValue(d.getDefaultProfile().getDisplayValue())
                    .setBuyerTaxId(d.getDefaultProfile().getBuyerTaxId())
                    .setBuyerName(d.getDefaultProfile().getBuyerName())
                    .setIsDefault(d.getDefaultProfile().getIsDefault())
                    .setLabel(d.getDefaultProfile().getLabel()));
        }
        if (d.hasIntakeLimit()) {
            b.setIntakeLimit(CheckoutInvoiceIntakeLimit.newBuilder()
                    .setOrderCountUsed(d.getIntakeLimit().getOrderCountUsed())
                    .setOrderCountLimit(d.getIntakeLimit().getOrderCountLimit())
                    .setAmountUsed(d.getIntakeLimit().getAmountUsed())
                    .setAmountLimit(d.getIntakeLimit().getAmountLimit())
                    .setBlocked(d.getIntakeLimit().getBlocked()));
        }
        return b.build();
    }

    private Map<UUID, Long> allocateShareDiscount(List<ResolvedItem> items, long discountAmount) {
        Map<UUID, Long> result = new LinkedHashMap<>();
        if (discountAmount <= 0 || items.isEmpty()) {
            for (ResolvedItem r : items) result.put(r.skuId(), 0L);
            return result;
        }
        long totalSubtotal = items.stream().mapToLong(i -> i.unitPrice() * i.quantity()).sum();
        if (totalSubtotal <= 0) {
            for (ResolvedItem r : items) result.put(r.skuId(), 0L);
            return result;
        }
        long allocated = 0;
        for (int i = 0; i < items.size(); i++) {
            ResolvedItem r = items.get(i);
            long share;
            if (i == items.size() - 1) {
                share = discountAmount - allocated;
            } else {
                long itemSubtotal = r.unitPrice() * r.quantity();
                share = Math.round((double) discountAmount * itemSubtotal / totalSubtotal);
                allocated += share;
            }
            result.put(r.skuId(), Math.max(0, share));
        }
        return result;
    }

    private void comparePriceSnapshot(String snapshotJson, long newSubtotal,
                                       long newDiscount, long newTotalAmount) {
        if ("1".equals(snapshotJson)) {
            return;
        }

        JsonNode snapshot;
        try {
            snapshot = objectMapper.readTree(snapshotJson);
        } catch (Exception e) {
            log.warn("CheckoutService.comparePriceSnapshot.parseFailed", "金額快照解析失敗，跳過比對: " + e.getMessage());
            return;
        }

        long oldSubtotal = snapshot.path("subtotal").asLong(0);
        long oldDiscount = snapshot.path("discount").asLong(0);
        long oldTotalAmount = snapshot.path("totalAmount").asLong(0);

        List<String> reasons = new ArrayList<>();
        List<String> reasonLabels = new ArrayList<>();

        if (oldSubtotal != newSubtotal) {
            reasons.add("PRODUCT_PRICE");
            reasonLabels.add("商品價格");
        }
        if (oldDiscount != newDiscount) {
            if (newDiscount == 0 && oldDiscount > 0) {
                reasons.add("COUPON_INVALID");
                reasonLabels.add("優惠券已失效");
            } else {
                reasons.add("COUPON_DISCOUNT");
                reasonLabels.add("優惠券折扣");
            }
        }

        if (reasons.isEmpty()) {
            if (oldTotalAmount != newTotalAmount) {
                reasons.add("AMOUNT_CALCULATION");
                reasonLabels.add("金額計算");
            }
        }

        if (!reasons.isEmpty()) {
            String message;
            if (reasons.size() == 1) {
                message = switch (reasons.get(0)) {
                    case "PRODUCT_PRICE" -> "商品價格已變動，請重新確認訂單";
                    case "COUPON_INVALID" -> "優惠券已失效，請重新確認訂單";
                    case "COUPON_DISCOUNT" -> "優惠券折扣金額已變更，請重新確認訂單";
                    default -> "訂單金額計算異常，請重新確認訂單";
                };
            } else {
                message = "訂單金額已變動（" + String.join("、", reasonLabels) + "），請重新確認訂單";
            }

            log.warn("CheckoutService.comparePriceSnapshot.mismatch",
                    "金額變動: " + message
                            + ", old=" + oldTotalAmount + ", new=" + newTotalAmount
                            + ", reasons=" + reasons);

            throw new CheckoutPriceChangedException(
                    message, oldTotalAmount, newTotalAmount,
                    newSubtotal, OrderConstants.CHECKOUT_SHIPPING_FEE, newDiscount, reasons);
        }
    }
}
