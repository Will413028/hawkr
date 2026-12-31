import { create, toJsonString } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	AfterSaleType,
	CancelSellerOrderResponseSchema,
	GetSellerOrderResponseSchema,
	GetSellerOrderStatusCountsResponseSchema,
	ListSellerOrdersResponseSchema,
	OrderRefundState,
	OrderSource,
	OrderStatus,
	RefundSellerOrderResponseSchema,
	ReturnReason,
	ReturnRequestStatus,
	RevealRecipientContactResponseSchema,
	ShipOrderResponseSchema,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";

export const FAKE_ORDER_NO = "HKE2E0001";
export const MASKED_NAME = "王＊＊";
export const REVEALED_NAME = "王小明";
export const REVEALED_PHONE = "0912345678";
export const REVEALED_NOTE = "請放管理室";

const money = (units: number) => ({
	currencyCode: "TWD",
	units: BigInt(units),
});

const line = {
	id: "line-1",
	productId: "e2e-product",
	skuId: "e2e-sku",
	productTitle: "代行測試芭樂",
	quantity: 2,
	unitPrice: money(300),
	lineTotal: money(600),
};

const recipient = (name: string, phone: string) => ({
	name,
	phone,
	address: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
		addressLines: ["測試路 1 號"],
	},
});

const masked = recipient(MASKED_NAME, "09＊＊＊＊＊＊78");
const buyer = { buyerId: "88", displayName: "買家甲" };

export function createOrderBook({
	startsShipped = false,
	returnOpen = false,
}: {
	startsShipped?: boolean;
	returnOpen?: boolean;
} = {}) {
	let shipped = startsShipped;
	let cancelled = false;
	const refunded: { units: number; reason: string }[] = [];
	const refundOf = (units: number) => ({
		state: OrderRefundState.IN_PROGRESS,
		amount: money(units),
	});
	const sellerRefund = (
		entry: { units: number; reason: string },
		index: number,
	) => ({
		id: `seller-refund-${index + 1}`,
		amount: money(entry.units),
		reason: entry.reason,
		createdAt: placedAt(),
		refund: refundOf(entry.units),
	});
	const status = () => {
		if (cancelled) return OrderStatus.CANCELLED;
		return shipped ? OrderStatus.SHIPPED : OrderStatus.PAID;
	};
	const placedAt = () => timestampFromDate(new Date("2026-12-22T04:00:00Z"));
	return {
		answer(method: string, body: Record<string, unknown>): string | null {
			switch (method) {
				case "GetSellerOrderStatusCounts":
					return toJsonString(
						GetSellerOrderStatusCountsResponseSchema,
						create(GetSellerOrderStatusCountsResponseSchema, {
							pendingShipment: BigInt(shipped ? 0 : 1),
							inProgress: BigInt(shipped ? 1 : 0),
						}),
					);
				case "ListSellerOrders":
					return toJsonString(
						ListSellerOrdersResponseSchema,
						create(ListSellerOrdersResponseSchema, {
							orders: [
								{
									orderNo: FAKE_ORDER_NO,
									status: status(),
									buyer,
									recipient: masked,
									lines: [line],
									payableAmount: money(660),
									placedAt: placedAt(),
									paidAt: placedAt(),
								},
							],
						}),
					);
				case "GetSellerOrder":
					return toJsonString(
						GetSellerOrderResponseSchema,
						create(GetSellerOrderResponseSchema, {
							order: {
								orderNo: FAKE_ORDER_NO,
								status: status(),
								source: OrderSource.CATALOG,
								buyer,
								lines: [line],
								amounts: {
									itemsSubtotal: money(600),
									shippingFee: money(60),
									discountAmount: money(0),
									payableAmount: money(660),
								},
								recipient: masked,
								timeline: { placedAt: placedAt(), paidAt: placedAt() },
								refunds: refunded.map((entry) => refundOf(entry.units)),
								sellerRefunds: refunded.map(sellerRefund),
								afterSales: returnOpen
									? [
											{
												id: "after-sale-1",
												orderNo: FAKE_ORDER_NO,
												type: AfterSaleType.RETURN,
												createdAt: placedAt(),
												detail: {
													case: "returnRequest" as const,
													value: {
														status: ReturnRequestStatus.REQUESTED,
														reason: ReturnReason.CHANGE_OF_MIND,
														respondDueAt: timestampFromDate(
															new Date("2099-01-01T00:00:00Z"),
														),
													},
												},
											},
										]
									: [],
							},
						}),
					);
				case "RevealRecipientContact":
					return toJsonString(
						RevealRecipientContactResponseSchema,
						create(RevealRecipientContactResponseSchema, {
							recipient: recipient(REVEALED_NAME, REVEALED_PHONE),
							buyerNote: REVEALED_NOTE,
						}),
					);
				case "RefundSellerOrder": {
					const amount = body.amount as { units?: string } | undefined;
					const entry = {
						units: Number(amount?.units ?? 0),
						reason: String(body.reason ?? ""),
					};
					refunded.push(entry);
					return toJsonString(
						RefundSellerOrderResponseSchema,
						create(RefundSellerOrderResponseSchema, {
							sellerRefund: sellerRefund(entry, refunded.length - 1),
						}),
					);
				}
				case "CancelSellerOrder":
					cancelled = true;
					return toJsonString(
						CancelSellerOrderResponseSchema,
						create(CancelSellerOrderResponseSchema, {
							orderNo: FAKE_ORDER_NO,
							status: OrderStatus.CANCELLED,
							cancelledAt: placedAt(),
						}),
					);
				case "ShipOrder":
					shipped = true;
					return toJsonString(
						ShipOrderResponseSchema,
						create(ShipOrderResponseSchema, {
							orderNo: FAKE_ORDER_NO,
							status: OrderStatus.SHIPPED,
						}),
					);
				default:
					return null;
			}
		},
	};
}
