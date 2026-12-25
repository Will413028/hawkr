import {
	type AfterSale,
	type AfterSaleSummary,
	AfterSaleType,
	type OrderRefund,
	OrderRefundState,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import type { MoneyValue } from "@hawkr/api/proto/money";
import {
	commonUnknown,
	orderingAfterSaleOpenBadge,
	orderingAfterSaleSellerReplyBadge,
	orderingNotReceivedReportStatus,
	orderingNotReceivedReportStatusSellerLabel,
	orderingOrderRefundPartiallyRefunded,
	orderingOrderRefundState,
	orderingReturnRequestStatus,
	orderingReturnRequestStatusSellerLabel,
} from "@hawkr/ui-text/keys";
import {
	refundBadgeStatus,
	refundStateText,
} from "@/features/orders/components/orderPresentation";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import {
	awaitsSellerReply,
	daysLeft,
	isFullyRefunded,
	isOpenAfterSale,
	notReceivedStatusOf,
	primaryRefund,
	returnStatusOf,
} from "@/lib/orders/after-sale";

export type AfterSaleRole = "buyer" | "seller";

export interface AfterSaleBadge {
	text: string;
	tone: OrderStatus;
}

export function afterSaleStatusText(
	ut: UiText,
	entry: AfterSale | AfterSaleSummary,
	role: AfterSaleRole,
): string {
	if (entry.refundRevoked) {
		return (
			optionalText(ut, orderingOrderRefundState(OrderRefundState.REVOKED)) ??
			ut(commonUnknown())
		);
	}
	const returned = returnStatusOf(entry);
	const notReceived = notReceivedStatusOf(entry);
	const message =
		returned !== undefined
			? role === "seller"
				? orderingReturnRequestStatusSellerLabel(returned)
				: orderingReturnRequestStatus(returned)
			: notReceived !== undefined
				? role === "seller"
					? orderingNotReceivedReportStatusSellerLabel(notReceived)
					: orderingNotReceivedReportStatus(notReceived)
				: undefined;
	return optionalText(ut, message) ?? ut(commonUnknown());
}

export function afterSaleTypeKey(
	type: AfterSaleType,
): "typeReturn" | "typeNotReceived" {
	return type === AfterSaleType.NOT_RECEIVED ? "typeNotReceived" : "typeReturn";
}

export function refundLabel(
	ut: UiText,
	refund: OrderRefund,
	payable: MoneyValue | undefined,
	refunds: readonly OrderRefund[],
): string {
	return refund.state === OrderRefundState.REFUNDED &&
		!isFullyRefunded(payable, refunds)
		? ut(orderingOrderRefundPartiallyRefunded())
		: refundStateText(ut, refund);
}

export function orderAfterSaleBadge(
	ut: UiText,
	{
		role,
		entry,
		refunds,
		payable,
		now,
	}: {
		role: AfterSaleRole;
		entry: AfterSale | AfterSaleSummary | undefined;
		refunds: readonly OrderRefund[];
		payable: MoneyValue | undefined;
		now: number;
	},
): AfterSaleBadge | undefined {
	if (entry && isOpenAfterSale(entry)) {
		const due = "nextDueAt" in entry ? entry.nextDueAt : undefined;
		const text =
			role === "buyer"
				? ut(orderingAfterSaleOpenBadge())
				: awaitsSellerReply(entry)
					? ut(orderingAfterSaleSellerReplyBadge({ days: daysLeft(due, now) }))
					: afterSaleStatusText(ut, entry, "seller");
		return { text, tone: OrderStatus.PENDING_PAYMENT };
	}
	const refund = primaryRefund(refunds);
	if (!refund) return undefined;
	return {
		text: refundLabel(ut, refund, payable, refunds),
		tone: refundBadgeStatus(refund),
	};
}
