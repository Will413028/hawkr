import { authedFetch } from "../api/client";

export interface CheckoutItemInput {
	skuId: string;
	productId: string | number | undefined;
	quantity: number | string;
}

export interface CheckoutPreviewRequest {
	items: CheckoutItemInput[];
	deliveryTemp: string;
	couponTemplateId?: string;

	consolidated?: boolean;
}

export interface CheckoutPreviewResult {
	checkoutId: string;
	subtotal: bigint;

	shippingFee: bigint | null;
	discountAmount: bigint;
	totalPayAmount: bigint;

	raw: Record<string, unknown>;
}

export interface CheckoutConfirmRequest extends CheckoutPreviewRequest {
	checkoutId: string;
	recipientName?: string;
	recipientPhone?: string;
	shippingAddress?: string;
	shippingNote?: string;
	orderRemark?: string;
}

export interface CheckoutConfirmResult {
	orderNos: string[];
	totalPayAmount: bigint;
	raw: Record<string, unknown>;
}

export interface CheckoutValidationError {
	errorCode: string;
	errorMessage: string;
}

export interface UnavailableItem {
	skuId: string;
	skuName: string;
	reason: string;
	requestedQty: string;
	availableQty: string;
}

export interface CheckoutValidateResult {
	valid: boolean;
	deliveryTempIntersection: string[];
	errors: CheckoutValidationError[];
	unavailableItems: UnavailableItem[];
}

interface UnavailableItemWire {
	skuId?: string;
	skuName?: string;
	reason?: string;
	requestedQty?: string;
	availableQty?: string;
}

interface ValidateWireData {
	deliveryTempIntersection?: string[];
	errors?: Array<{ errorCode?: string; errorMessage?: string }>;
	unavailableItems?: UnavailableItemWire[];
	valid?: boolean;
}

function mapUnavailableItems(
	wires: UnavailableItemWire[] | undefined,
): UnavailableItem[] {
	if (!wires || wires.length === 0) return [];
	return wires.map((u) => ({
		skuId: String(u.skuId ?? ""),
		skuName: String(u.skuName ?? ""),
		reason: String(u.reason ?? ""),
		requestedQty: String(u.requestedQty ?? ""),
		availableQty: String(u.availableQty ?? ""),
	}));
}

function toRecord(value: unknown): Record<string, unknown> {
	return value && typeof value === "object"
		? (value as Record<string, unknown>)
		: {};
}

function pickString(data: Record<string, unknown>, keys: string[]): string {
	for (const key of keys) {
		const value = data[key];
		if (value != null && String(value) !== "") return String(value);
	}
	return "";
}

function parseExactInteger(value: unknown): bigint {
	if (typeof value === "bigint") return value;
	if (typeof value === "number") {
		if (!Number.isSafeInteger(value)) throw new RangeError();
		return BigInt(value);
	}
	if (typeof value === "string" && /^-?\d+$/.test(value)) {
		return BigInt(value);
	}
	throw new RangeError();
}

function pickBigInt(data: Record<string, unknown>, keys: string[]): bigint {
	for (const key of keys) {
		const value = data[key];
		if (value != null && value !== "") return parseExactInteger(value);
	}
	return BigInt(0);
}

function pickBigIntOrNull(
	data: Record<string, unknown>,
	keys: string[],
): bigint | null {
	for (const key of keys) {
		const value = data[key];
		if (value != null && value !== "") return parseExactInteger(value);
	}
	return null;
}

function normalizeItems(items: CheckoutItemInput[]) {
	return items
		.filter((i) => i.skuId && i.productId != null && Number(i.quantity) > 0)
		.map((i) => {
			const quantity = Number(i.quantity);
			return {
				skuId: String(i.skuId),
				productId: String(i.productId),
				quantity: String(quantity),
			};
		});
}

function checkoutPayload(body: CheckoutPreviewRequest) {
	return {
		items: normalizeItems(body.items),
		deliveryTemp: body.deliveryTemp,
		...(body.couponTemplateId
			? { couponTemplateId: body.couponTemplateId }
			: {}),
		...(body.consolidated ? { consolidated: true } : {}),
	};
}

export async function validateCheckoutItems(
	items: CheckoutItemInput[],
): Promise<CheckoutValidateResult> {
	const env = await authedFetch<ValidateWireData>("/app/checkout/validate", {
		method: "POST",
		json: {
			items: normalizeItems(items),
		},
	});
	const data = env.data ?? {};
	return {
		valid: Boolean(data.valid),
		deliveryTempIntersection: (data.deliveryTempIntersection ?? []).map(String),
		errors: (data.errors ?? []).map((e) => ({
			errorCode: String(e.errorCode ?? ""),
			errorMessage: String(e.errorMessage ?? ""),
		})),
		unavailableItems: mapUnavailableItems(data.unavailableItems),
	};
}

export async function previewCheckout(
	body: CheckoutPreviewRequest,
): Promise<CheckoutPreviewResult> {
	const env = await authedFetch<Record<string, unknown>>(
		"/app/checkout/preview",
		{
			method: "POST",
			json: checkoutPayload(body),
		},
	);
	const data = toRecord(env.data);
	return {
		checkoutId: pickString(data, ["checkoutId", "checkout_id", "id"]),
		subtotal: pickBigInt(data, [
			"subtotal",
			"itemSubtotal",
			"itemsSubtotal",
			"totalOriginalAmount",
			"total_original_amount",
		]),
		shippingFee: pickBigIntOrNull(data, [
			"totalShippingFee",
			"total_shipping_fee",
			"shippingFee",
			"shipping_fee",
			"freight",
			"deliveryFee",
		]),
		discountAmount: pickBigInt(data, [
			"totalDiscount",
			"total_discount",
			"discountAmount",
			"discount_amount",
			"couponDiscount",
			"coupon_discount",
		]),
		totalPayAmount: pickBigInt(data, [
			"totalActualAmount",
			"total_actual_amount",
			"totalPayAmount",
			"total_pay_amount",
			"payAmount",
			"amount",
			"grandTotal",
			"total",
		]),
		raw: data,
	};
}

export async function confirmCheckout(
	body: CheckoutConfirmRequest,
): Promise<CheckoutConfirmResult> {
	const wirePayload = {
		...checkoutPayload(body),
		checkoutId: body.checkoutId,
		shippingNote: body.shippingNote ?? "",
		orderRemark: body.orderRemark ?? "",
		recipientName: body.recipientName ?? "",
		recipientPhone: body.recipientPhone ?? "",
		...(body.shippingAddress ? { shippingAddress: body.shippingAddress } : {}),
	};
	if (process.env.NODE_ENV !== "production") {
		console.warn(
			"[checkout] confirm wire payload:",
			JSON.stringify(wirePayload, null, 2),
		);
	}
	const env = await authedFetch<Record<string, unknown>>(
		"/app/checkout/confirm",
		{
			method: "POST",
			json: wirePayload,
		},
	);
	const data = toRecord(env.data);
	const rawOrderNos =
		data.orderNos ??
		data.order_nos ??
		data.orderNumbers ??
		data.order_no ??
		data.orderNo;
	const orderNos = Array.isArray(rawOrderNos)
		? rawOrderNos.map(String).filter(Boolean)
		: rawOrderNos != null && String(rawOrderNos) !== ""
			? [String(rawOrderNos)]
			: [];
	return {
		orderNos,
		totalPayAmount: pickBigInt(data, [
			"totalPayAmount",
			"total_pay_amount",
			"payAmount",
			"amount",
			"grandTotal",
			"total",
		]),
		raw: data,
	};
}
