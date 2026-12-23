import {
	type OrderLine,
	OrderStatus,
	type SellerOrderListItem,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { commonUnit, commonUnknown } from "@hawkr/ui-text/keys";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export function orderQuantityText(
	ut: UiText,
	lines: readonly OrderLine[],
): string {
	const [first] = lines;
	if (lines.length === 1 && first.unit !== undefined) {
		const unit =
			optionalText(ut, commonUnit(first.unit)) ?? ut(commonUnknown());
		return `${first.quantity} ${unit}`;
	}
	return String(lines.reduce((sum, line) => sum + line.quantity, 0));
}

export function orderProductText(order: SellerOrderListItem): string {
	return order.lines[0]?.productTitle.trim() || "—";
}

export function sellerOrderStatusClass(status: OrderStatus): string {
	switch (status) {
		case OrderStatus.SHIPPED:
			return "seller-orders__status--shipping";
		case OrderStatus.COMPLETED:
			return "seller-orders__status--complete";
		case OrderStatus.CANCELLED:
			return "seller-orders__status--muted";
		default:
			return "seller-orders__status--pending";
	}
}
