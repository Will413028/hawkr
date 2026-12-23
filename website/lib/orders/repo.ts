import { authedFetch } from "../api/client";
import { OrderStatus as CodeMetaOrderStatus } from "../codemeta/enums";
import type { Order } from "./types";

const STATUS_NAME_BY_VALUE: Record<string, string> = {
	[CodeMetaOrderStatus.PENDING_PAYMENT]: "pending_payment",
	[CodeMetaOrderStatus.PAID]: "paid",
	[CodeMetaOrderStatus.PENDING_SHIPMENT]: "preparing",
	[CodeMetaOrderStatus.IN_TRANSIT]: "shipping",
	[CodeMetaOrderStatus.WAITING_PICKUP]: "waiting_pickup",
	[CodeMetaOrderStatus.SHIPPING_ABNORMAL]: "shipping_abnormal",
	[CodeMetaOrderStatus.DELIVERED]: "delivered",
	[CodeMetaOrderStatus.COMPLETED]: "completed",
	[CodeMetaOrderStatus.PARTIALLY_REFUNDED]: "partially_refunded",
	[CodeMetaOrderStatus.FULLY_REFUNDED]: "refunded",
	[CodeMetaOrderStatus.CANCELLED]: "cancelled",
};

function normalizeStatus(raw: unknown): string {
	const code = String(raw ?? "");
	if (!code) return "pending_payment";
	return STATUS_NAME_BY_VALUE[code] ?? code;
}

const ITEMS_KEY_ALIASES = [
	"items",
	"orderItemEntityList",
	"orderItems",
	"orderItemList",
	"orderItemVos",
	"itemList",
	"orderItemEntities",
	"orderItemDtos",
	"orderItemRspList",
	"orderItemResps",
	"products",
	"productList",
	"orderProducts",
	"goods",
	"goodsList",
	"details",
	"detailList",
	"orderDetails",
	"orderDetailList",
	"skuList",
	"skus",
] as const;

function pickFirst<T = unknown>(
	source: Record<string, unknown>,
	keys: readonly string[],
): T | undefined {
	for (const k of keys) {
		const v = source[k];
		if (v !== undefined && v !== null && v !== "") return v as T;
	}
	return undefined;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
	if (!value || typeof value !== "object" || Array.isArray(value))
		return undefined;
	return value as Record<string, unknown>;
}

function pickFirstRecord(
	source: Record<string, unknown>,
	keys: readonly string[],
): Record<string, unknown> | undefined {
	for (const k of keys) {
		const record = asRecord(source[k]);
		if (record) return record;
	}
	return undefined;
}

function pickFirstArray(
	source: Record<string, unknown>,
	keys: readonly string[],
): unknown[] | undefined {
	for (const k of keys) {
		const value = source[k];
		if (Array.isArray(value)) return value;
	}
	return undefined;
}

function numberOrFallback(value: unknown, fallback: number): number {
	const numeric = Number(value);
	return Number.isFinite(numeric) ? numeric : fallback;
}

function normalizeTimestamp(value: unknown): number | null | undefined {
	if (value === null) return null;
	if (value === undefined || value === "") return undefined;
	if (typeof value === "number") return value;
	if (typeof value === "string") {
		const numeric = Number(value);
		if (!Number.isNaN(numeric)) return numeric;
		const parsed = Date.parse(value);
		if (!Number.isNaN(parsed)) return parsed;
	}
	return undefined;
}

function extractItemsList(raw: Record<string, unknown>): unknown[] {
	for (const k of ITEMS_KEY_ALIASES) {
		const v = raw[k];
		if (Array.isArray(v) && v.length > 0) return v;
	}
	const nested = (raw.order ?? raw.orderInfo) as
		| Record<string, unknown>
		| undefined;
	if (nested) {
		for (const k of ITEMS_KEY_ALIASES) {
			const v = nested[k];
			if (Array.isArray(v) && v.length > 0) return v;
		}
	}
	return [];
}

function normalizeOrderItem(
	it: Record<string, unknown>,
): Order["items"][number] {
	const image = pickFirst<string>(it, ["imageKey"]);

	const name = String(
		pickFirst(it, [
			"productName",
			"skuName",
			"name",
			"goodsName",
			"title",
			"spuName",
		]) ?? "",
	);

	const price = String(
		pickFirst(it, ["unitPrice", "price", "salePrice", "originalPrice"]) ?? "0",
	);

	const quantity =
		(pickFirst(it, [
			"skuQuantity",
			"quantity",
			"count",
			"num",
			"qty",
			"buyNum",
		]) as string | number | undefined) ?? 0;

	const productId =
		(pickFirst(it, ["spuId", "productId", "goodsId", "spu_id", "spu"]) as
			| string
			| number
			| undefined) ?? "";

	const skuId = String(
		pickFirst(it, ["skuId", "sku_id", "sku", "skuCode", "skuNo"]) ?? "",
	);

	return {
		orderItemId: (it.orderItemId ?? it.id ?? "") as string | number,
		productId,
		skuId,
		name,
		specName: pickFirst<string>(it, ["specName", "spec", "skuSpec", "variant"]),
		image,
		price,
		quantity,
		subtotal: pickFirst<string>(it, ["subtotal", "totalAmount", "lineTotal"]),
		reviewed: it.reviewed === true,
	};
}

export function normalizeOrder(raw: Record<string, unknown>): Order {
	const itemsRaw = extractItemsList(raw) as Record<string, unknown>[];
	const items = itemsRaw.map(normalizeOrderItem);
	const shipping =
		pickFirstRecord(raw, [
			"shipping",
			"shippingInfo",
			"shipping_info",
			"delivery",
			"deliveryInfo",
			"logistics",
			"logisticsInfo",
		]) ?? {};
	const hasShipping =
		Object.keys(shipping).length > 0 ||
		pickFirst(raw, [
			"receiverName",
			"receiver_name",
			"recipientName",
			"recipient_name",
			"consigneeName",
			"consignee_name",
			"shippingAddress",
			"shipping_address",
			"receiverAddress",
			"receiver_address",
			"recipientAddress",
			"recipient_address",
			"detailAddress",
			"detail_address",
			"recipientPhone",
			"recipient_phone",
			"receiverPhone",
			"receiver_phone",
			"buyerPhone",
			"buyer_phone",
			"shippingMethod",
			"shipMethod",
			"shipping_method",
			"deliveryType",
			"delivery_type",
			"receiptPhotoKeys",
		]) !== undefined;
	const payment = pickFirstRecord(raw, [
		"payment",
		"paymentInfo",
		"payment_info",
		"payInfo",
		"pay_info",
	]);
	const paymentTradeNo =
		pickFirst<string>(payment ?? {}, [
			"tradeNo",
			"trade_no",
			"transactionId",
			"transaction_id",
			"payNo",
			"pay_no",
		]) ??
		pickFirst<string>(raw, [
			"tradeNo",
			"trade_no",
			"transactionId",
			"transaction_id",
			"payNo",
			"pay_no",
		]);
	const paymentMethod =
		pickFirst<string>(payment ?? {}, [
			"method",
			"paymentMethod",
			"payment_method",
			"paymentType",
			"payment_type",
			"payMethod",
			"pay_method",
		]) ??
		pickFirst<string>(raw, [
			"paymentMethod",
			"payment_method",
			"paymentType",
			"payment_type",
			"payMethod",
			"pay_method",
			"payType",
			"pay_type",
		]);
	const paymentStatus =
		pickFirst<string>(payment ?? {}, [
			"status",
			"paymentStatus",
			"payment_status",
			"payStatus",
			"pay_status",
		]) ??
		pickFirst<string>(raw, [
			"paymentStatus",
			"payment_status",
			"payStatus",
			"pay_status",
		]);
	const paymentPaidAt = normalizeTimestamp(
		pickFirst(payment ?? {}, [
			"paidAt",
			"paid_at",
			"payTime",
			"pay_time",
			"paymentTime",
			"payment_time",
		]) ??
			pickFirst(raw, [
				"paidAt",
				"paid_at",
				"payTime",
				"pay_time",
				"paymentTime",
				"payment_time",
			]),
	);
	const paymentAmount =
		pickFirst<string>(payment ?? {}, [
			"amount",
			"paymentAmount",
			"payment_amount",
			"payAmount",
			"pay_amount",
		]) ??
		pickFirst<string>(raw, [
			"paymentAmount",
			"payment_amount",
			"payAmount",
			"pay_amount",
			"totalActualAmount",
			"total_actual_amount",
		]);
	const hasPayment = Boolean(
		payment ||
			paymentTradeNo ||
			paymentMethod ||
			paymentStatus ||
			paymentPaidAt !== undefined ||
			paymentAmount,
	);
	const buyerName = (pickFirst<string>(raw, [
		"buyerNickname",
		"buyer_nickname",
		"buyerName",
		"buyer_name",
		"customerName",
		"customer_name",
		"userName",
		"user_name",
		"nickname",
		"nickName",
		"nick_name",
		"realName",
		"real_name",
	]) ?? "") as string;
	const buyerAvatar = (pickFirst<string>(raw, ["avatarKey"]) ?? "") as string;
	const buyerId = String(pickFirst(raw, ["buyerId"]) ?? "");
	const sellerObj =
		asRecord(raw.seller) ??
		asRecord(raw.store) ??
		asRecord(raw.shop) ??
		asRecord(raw.merchant) ??
		asRecord(raw.sellerInfo) ??
		asRecord(raw.seller_info);
	const storeId = String(pickFirst(raw, ["storeId"]) ?? "");
	const storeCode =
		typeof raw.storeCode === "string"
			? raw.storeCode.trim() || undefined
			: undefined;
	const sellerName =
		pickFirst<string>(raw, [
			"sellerName",
			"seller_name",
			"storeName",
			"store_name",
			"shopName",
			"shop_name",
			"merchantName",
			"merchant_name",
		]) ??
		pickFirst<string>(sellerObj ?? {}, [
			"name",
			"sellerName",
			"seller_name",
			"storeName",
			"store_name",
			"shopName",
			"shop_name",
		]);
	const sellerLogo =
		typeof raw.logoUrl === "string"
			? raw.logoUrl.trim() || undefined
			: undefined;

	const reviewRecord = pickFirstRecord(raw, ["review"]);
	const review = reviewRecord
		? {
				rating: Number(
					pickFirst<string | number>(reviewRecord, ["rating"]) ?? 0,
				),
				content: pickFirst<string>(reviewRecord, ["content"]) ?? "",
				imageUrls: Array.isArray(reviewRecord.imageUrls)
					? (reviewRecord.imageUrls as string[])
					: [],
				createdAt: pickFirst<string>(reviewRecord, ["createdAt", "created_at"]),
			}
		: null;

	return {
		orderNo: String(raw.orderNo ?? raw.order_no ?? ""),
		storeId,
		storeCode,
		sellerName,
		sellerLogo,
		buyerName: buyerName || undefined,
		buyerAvatar: buyerAvatar || undefined,
		buyerId: buyerId || undefined,
		status: normalizeStatus(raw.status),
		totalActualAmount: String(
			pickFirst(raw, [
				"totalActualAmount",
				"total_actual_amount",
				"totalAmount",
				"total_amount",
				"payAmount",
				"pay_amount",
				"paymentAmount",
				"payment_amount",
				"serverPayAmount",
				"orderAmount",
			]) ?? "0",
		),
		totalOriginalAmount: pickFirst<string>(raw, [
			"totalOriginalAmount",
			"total_original_amount",
			"originalAmount",
			"original_amount",
		]),
		shippingFee: (pickFirst(raw, [
			"freightAmount",
			"freight_amount",
			"shippingFee",
			"shipping_fee",
			"deliveryFee",
			"delivery_fee",
			"postage",
			"freight",
			"fare",
			"shipping",
			"logisticsFee",
		]) ?? undefined) as string | undefined,
		discount: (pickFirst(raw, [
			"discountAmount",
			"discount_amount",
			"couponAmount",
			"coupon_amount",
			"promotionAmount",
			"promotion_amount",
			"reduceAmount",
			"reduce_amount",
			"discountTotal",
			"discount_total",
			"discount",
		]) ?? undefined) as string | undefined,
		platformFee: (pickFirst(raw, [
			"platformFee",
			"platform_fee",
			"commission",
			"commissionAmount",
			"commission_amount",
		]) ?? undefined) as string | undefined,
		sellerNetAmount: (pickFirst(raw, [
			"sellerNetAmount",
			"seller_net_amount",
			"sellerSettleAmount",
			"seller_settle_amount",
			"merchantAmount",
			"merchant_amount",
		]) ?? undefined) as string | undefined,
		createdAt:
			normalizeTimestamp(
				pickFirst(raw, [
					"createdAt",
					"created_at",
					"createTime",
					"create_time",
				]),
			) ?? 0,
		paidAt: normalizeTimestamp(
			pickFirst(raw, [
				"paidAt",
				"paid_at",
				"payTime",
				"pay_time",
				"paymentTime",
				"payment_time",
			]),
		),
		paymentDeadline: normalizeTimestamp(
			pickFirst(raw, [
				"paymentDeadline",
				"payment_deadline",
				"payDeadline",
				"pay_deadline",
				"paymentExpireAt",
				"payment_expire_at",
				"payExpireAt",
				"pay_expire_at",
			]) ??
				pickFirst(payment ?? {}, [
					"paymentDeadline",
					"payment_deadline",
					"expireAt",
					"expire_at",
				]),
		),
		autoCancelAt: normalizeTimestamp(
			pickFirst(raw, [
				"autoCancelAt",
				"auto_cancel_at",
				"processingDeadline",
				"processing_deadline",
			]),
		),
		autoCompleteAt: normalizeTimestamp(
			pickFirst(raw, [
				"autoCompleteAt",
				"auto_complete_at",
				"completionDeadline",
				"completion_deadline",
			]),
		),
		countdownPausedAt: normalizeTimestamp(
			pickFirst(raw, [
				"countdownPausedAt",
				"countdown_paused_at",
				"autoCompletePausedAt",
				"auto_complete_paused_at",
			]),
		),
		cancelReason: pickFirst<string>(raw, [
			"cancelReason",
			"cancel_reason",
			"cancellationReason",
			"cancellation_reason",
		]),
		cancelByRole: pickFirst<string>(raw, [
			"cancelByRole",
			"cancel_by_role",
			"cancelRole",
			"cancel_role",
			"cancelledByRole",
			"cancelled_by_role",
		]),
		cancelRemark: pickFirst<string>(raw, [
			"cancelRemark",
			"cancel_remark",
			"cancelNote",
			"cancel_note",
			"cancellationRemark",
			"cancellation_remark",
		]),
		items,
		shipping: hasShipping
			? {
					receiverName: (pickFirst<string>(shipping, [
						"receiverName",
						"receiver_name",
						"recipientName",
						"recipient_name",
						"consigneeName",
						"consignee_name",
						"name",
					]) ??
						pickFirst<string>(raw, [
							"consigneeName",
							"consignee_name",
							"receiverName",
							"receiver_name",
							"recipientName",
							"recipient_name",
						])) as string | undefined,
					receiverPhone: (pickFirst<string>(shipping, [
						"receiverPhone",
						"receiver_phone",
						"phone",
						"mobile",
						"tel",
						"contactPhone",
						"contact_phone",
					]) ??
						pickFirst<string>(raw, [
							"recipientPhone",
							"recipient_phone",
							"phone",
							"mobile",
							"buyerPhone",
							"buyer_phone",
							"receiverPhone",
							"receiver_phone",
						])) as string | undefined,
					address:
						pickFirst<string>(shipping, [
							"address",
							"shippingAddress",
							"shipping_address",
							"receiverAddress",
							"receiver_address",
							"recipientAddress",
							"recipient_address",
							"detailAddress",
							"detail_address",
							"fullAddress",
							"full_address",
						]) ??
						pickFirst<string>(raw, [
							"shippingAddress",
							"shipping_address",
							"receiverAddress",
							"receiver_address",
							"recipientAddress",
							"recipient_address",
							"detailAddress",
							"detail_address",
							"fullAddress",
							"full_address",
						]),
					city:
						pickFirst<string>(shipping, ["city", "county", "countyName"]) ??
						pickFirst<string>(raw, ["city", "county", "countyName"]),
					district:
						pickFirst<string>(shipping, [
							"district",
							"districtName",
							"township",
							"area",
						]) ??
						pickFirst<string>(raw, [
							"district",
							"districtName",
							"township",
							"area",
						]),
					method:
						pickFirst<string>(shipping, [
							"method",
							"shippingMethod",
							"shipping_method",
							"shipMethod",
							"ship_method",
							"deliveryType",
							"delivery_type",
						]) ??
						pickFirst<string>(raw, [
							"shippingMethod",
							"shipping_method",
							"shipMethod",
							"ship_method",
							"deliveryType",
							"delivery_type",
						]),
					deliveredAt: normalizeTimestamp(
						pickFirst(shipping, [
							"deliveredAt",
							"delivered_at",
							"receiptTime",
							"receipt_time",
						]) ??
							pickFirst(raw, [
								"deliveredAt",
								"delivered_at",
								"receiptTime",
								"receipt_time",
							]),
					),
					shipmentStatus:
						pickFirst<string>(shipping, [
							"shipmentStatus",
							"shipment_status",
							"shippingStatus",
							"shipping_status",
						]) ??
						pickFirst<string>(raw, [
							"shipmentStatus",
							"shipment_status",
							"shippingStatus",
							"shipping_status",
						]),
				}
			: undefined,
		payment: hasPayment
			? {
					tradeNo: paymentTradeNo,
					method: paymentMethod,
					status: paymentStatus,
					paidAt: paymentPaidAt,
					amount: paymentAmount,
				}
			: undefined,
		canConfirm: raw.canConfirm === true,
		canReview: raw.canReview === true,
		canRefund: raw.canRefund === true,
		isReviewed: raw.isReviewed === true,
		review,
	};
}

export async function fetchOrder(orderNo: string): Promise<Order> {
	const env = await authedFetch<Record<string, unknown>>(
		`/app/orders/${encodeURIComponent(orderNo)}`,
	);
	return normalizeOrder(env.data ?? {});
}
