import {
	AFTER_SALE_STATUS,
	type AfterSaleCase,
	afterSaleIsTerminal,
} from "@/lib/after-sales";
import type { Order } from "@/lib/orders/types";
import { isTcatCalled } from "@/lib/seller/shipment";

export type SellerOrderTabKey =
	| "pending"
	| "in_transit"
	| "completed"
	| "aftersale";

const PENDING_STATUSES = new Set(["paid", "preparing"]);
const IN_TRANSIT_STATUSES = new Set([
	"shipping",
	"waiting_pickup",
	"shipping_abnormal",
	"delivered",
]);

const COMPLETED_STATUSES = new Set([
	"completed",
	"cancelled",
	"refunded",
	"partially_refunded",
	"after_sale",
]);

export const SELLER_ORDER_TAB_LABEL: Readonly<
	Record<SellerOrderTabKey, string>
> = {
	pending: "待出貨",
	in_transit: "配送中",
	completed: "已結束",
	aftersale: "售後處理",
};

const NON_CLASSIFYING_AFTER_SALE_STATUSES = new Set([
	AFTER_SALE_STATUS.REJECTED,
	AFTER_SALE_STATUS.CANCELLED,
]);

export function afterSaleOverridesOrderLifecycle(
	afterSale: AfterSaleCase | undefined,
): afterSale is AfterSaleCase {
	return Boolean(
		afterSale &&
			!NON_CLASSIFYING_AFTER_SALE_STATUSES.has(afterSale.status as never),
	);
}

export function sellerOrderTabFor(
	order: Order,
	afterSale?: AfterSaleCase,
): SellerOrderTabKey | null {
	if (afterSaleOverridesOrderLifecycle(afterSale)) {
		return afterSaleIsTerminal(afterSale) ? "completed" : "aftersale";
	}

	if (isTcatCalled(order.shipping)) return "in_transit";
	if (PENDING_STATUSES.has(order.status)) return "pending";
	if (IN_TRANSIT_STATUSES.has(order.status)) return "in_transit";
	if (COMPLETED_STATUSES.has(order.status)) return "completed";
	return null;
}
