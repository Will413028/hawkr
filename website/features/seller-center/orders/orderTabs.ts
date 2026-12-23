import { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";

export type SellerOrderTabKey = "pending" | "in_transit" | "completed";

export const SELLER_ORDER_TAB_KEYS: ReadonlyArray<SellerOrderTabKey> = [
	"pending",
	"in_transit",
	"completed",
];

export const SELLER_ORDER_TAB_STATUSES: Readonly<
	Record<SellerOrderTabKey, readonly OrderStatus[]>
> = {
	pending: [OrderStatus.PAID],
	in_transit: [OrderStatus.SHIPPED],
	completed: [OrderStatus.COMPLETED, OrderStatus.CANCELLED],
};
