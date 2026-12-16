import {
	ORDER_CANCEL_REASON_LABEL,
	ORDER_STATUS_LABEL,
	OrderCancelByRole,
	OrderStatus,
	PAYMENT_METHOD_LABEL,
	SHIPPING_METHOD_LABEL,
	SHIPPING_STATUS_LABEL,
} from "@/lib/codemeta/enums";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { type DelegatedOrderFilters, hasDelegatedOrderFilter } from "./filters";

export function orderStatusText(status: string, statusLabel: string): string {
	if (statusLabel) return statusLabel;
	return ORDER_STATUS_LABEL[status] ?? status;
}

export function shippingStatusText(
	status: string,
	statusLabel: string,
): string {
	if (statusLabel) return statusLabel;
	if (!status) return "";
	return SHIPPING_STATUS_LABEL[status] ?? status;
}

export function orderStatusTone(
	status: string,
): "pending" | "shipping" | "complete" | "cancelled" {
	switch (status) {
		case OrderStatus.PENDING_PAYMENT:
		case OrderStatus.PAID:
		case OrderStatus.PENDING_SHIPMENT:
			return "pending";
		case OrderStatus.IN_TRANSIT:
		case OrderStatus.WAITING_PICKUP:
		case OrderStatus.DELIVERED:
			return "shipping";
		case OrderStatus.COMPLETED:
			return "complete";
		default:
			return "cancelled";
	}
}

const TERMINAL_ORDER_STATUSES: ReadonlySet<string> = new Set<string>([
	OrderStatus.COMPLETED,
	OrderStatus.FULLY_REFUNDED,
	OrderStatus.CANCELLED,
]);

export function isTerminalOrderStatus(status: string): boolean {
	return TERMINAL_ORDER_STATUSES.has(status);
}

export function formatCancelNote(
	cancelByRole: string,
	cancelReason: string,
	cancelRemark: string,
): string {
	const title = cancelActorTitle(cancelByRole);
	const reason = cancelReason
		? (ORDER_CANCEL_REASON_LABEL[cancelReason] ?? cancelReason)
		: "";
	const detail = [reason, informativeRemark(cancelRemark, title, reason)]
		.filter(Boolean)
		.join("：");
	return detail ? `${title}：${detail}` : title;
}

function informativeRemark(
	cancelRemark: string,
	title: string,
	reason: string,
): string {
	const remark = cancelRemark.trim();
	if (!remark) return "";
	const kept = remark
		.split(/[：:；;]/)
		.map((segment) => segment.trim())
		.filter(
			(segment) =>
				segment !== "" && segment !== reason && !title.includes(segment),
		);
	return kept.length === 0 ? "" : kept.join("：");
}

function cancelActorTitle(cancelByRole: string): string {
	switch (cancelByRole) {
		case OrderCancelByRole.BUYER:
			return "買家取消訂單";
		case OrderCancelByRole.SELLER:
			return "賣家取消訂單";
		case OrderCancelByRole.SYSTEM:
			return "系統自動取消訂單";
		default:
			return "訂單已取消";
	}
}

export function delegatedOrdersEmptyCopy(
	filters: DelegatedOrderFilters,
): { title: string; description: string } | null {
	if (!hasDelegatedOrderFilter(filters)) return null;
	const conditions: string[] = [];
	if (filters.status) {
		conditions.push(`狀態為「${orderStatusText(filters.status, "")}」`);
	}
	const keyword = filters.keyword.trim();
	if (keyword) conditions.push(`符合「${keyword}」`);
	const range = dateRangeText(filters.dateFrom, filters.dateTo);
	if (range) conditions.push(range);
	return {
		title: "目前的篩選條件沒有符合的訂單",
		description: `沒有${conditions.join("、")}的訂單。清除或放寬上方的篩選條件再看一次。`,
	};
}

function dateRangeText(dateFrom: string, dateTo: string): string {
	if (dateFrom && dateTo) return `建立於 ${dateFrom} 至 ${dateTo}`;
	if (dateFrom) return `建立於 ${dateFrom} 之後`;
	if (dateTo) return `建立於 ${dateTo} 之前`;
	return "";
}

export function formatOrderAmount(raw: string): string {
	return `NT$ ${Number(raw || 0).toLocaleString()}`;
}

export function formatOrderDateTime(raw: string): string {
	return raw ? formatTaipeiDateTime(raw) : "";
}

export function shippingMethodText(code: string): string {
	return code ? (SHIPPING_METHOD_LABEL[code] ?? "") : "";
}

export function paymentMethodText(code: string): string {
	return code ? (PAYMENT_METHOD_LABEL[code] ?? "") : "";
}

export function buyerInitial(displayName: string): string {
	return displayName.trim().slice(0, 1);
}

export function hasMoreThanOneItem(itemCount: string): boolean {
	return Number(itemCount) > 1;
}

export const DELEGATED_ORDER_STAT_CARDS = [
	{ status: "", label: "全部訂單", icon: "document", tint: "primary" },
	{ status: OrderStatus.PENDING_SHIPMENT, icon: "bag", tint: "accent" },
	{ status: OrderStatus.IN_TRANSIT, icon: "truck", tint: "info" },
	{ status: OrderStatus.COMPLETED, icon: "check", tint: "info" },
	{ status: OrderStatus.SHIPPING_ABNORMAL, icon: "danger", tint: "secondary" },
] as const;

export const DELEGATED_ORDER_STATUS_OPTIONS: ReadonlyArray<{
	value: string;
	label: string;
}> = [
	{ value: "", label: "全部狀態" },
	...Object.values(OrderStatus).map((code) => ({
		value: code,
		label: ORDER_STATUS_LABEL[code] ?? code,
	})),
];
