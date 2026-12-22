import { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";

export const PAGE_SIZE = 20;

export const LIST_PATH = "/admin/transactions";

export const STATUS_TABS = [
	OrderStatus.PENDING_PAYMENT,
	OrderStatus.PAID,
	OrderStatus.SHIPPED,
	OrderStatus.COMPLETED,
	OrderStatus.CANCELLED,
] as const;

export interface OrderFilters {
	orderNo: string;
	status: OrderStatus;
	buyerId: string;
	storeId: string;
}

export function parseOrderFilters(params: URLSearchParams): OrderFilters {
	const read = (name: string) => (params.get(name) ?? "").trim();
	const status = read("status");
	return {
		orderNo: read("order_no"),
		status:
			STATUS_TABS.find((v) => OrderStatus[v] === status) ??
			OrderStatus.UNSPECIFIED,
		buyerId: read("buyer_id"),
		storeId: read("store_id"),
	};
}

export function orderListHref(filters: Partial<OrderFilters>): string {
	const params = new URLSearchParams();
	if (filters.orderNo) params.set("order_no", filters.orderNo);
	if (filters.status) params.set("status", OrderStatus[filters.status]);
	if (filters.buyerId) params.set("buyer_id", filters.buyerId);
	if (filters.storeId) params.set("store_id", filters.storeId);
	const query = params.toString();
	return query ? `${LIST_PATH}?${query}` : LIST_PATH;
}

export function orderHref(orderNo: string): string {
	return `${LIST_PATH}/${encodeURIComponent(orderNo)}`;
}

export function searchOrdersRequest(filters: OrderFilters, pageToken: string) {
	return {
		orderNo: filters.orderNo,
		buyerId: filters.buyerId,
		storeId: filters.storeId,
		statuses: filters.status ? [filters.status] : [],
		pageSize: PAGE_SIZE,
		pageToken,
	};
}
