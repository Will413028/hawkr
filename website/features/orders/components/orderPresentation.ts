import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { PostalAddress } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import {
	Carrier,
	type OrderRefund,
	OrderRefundState,
	type OrderShipment,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	formatMoney,
	MoneyError,
	type MoneyValue,
} from "@hawkr/api/proto/money";
import { formatAddress } from "@hawkr/twaddr/lookup";
import {
	commonUnknown,
	orderingCarrier,
	orderingOrderRefundNotCompletedNotice,
	orderingOrderRefundRefundedAmount,
	orderingOrderRefundSellerNote,
	orderingOrderRefundState,
	orderingOrderStatus,
} from "@hawkr/ui-text/keys";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export function formatOrderMoney(money: MoneyValue | undefined): string {
	if (!money) throw new MoneyError("amount is missing");
	return formatMoney(money);
}

export const CARRIERS: readonly Carrier[] = [
	Carrier.BLACK_CAT,
	Carrier.HSINCHU_LOGISTICS,
	Carrier.CHUNGHWA_POST,
	Carrier.KERRY_TJ_LOGISTICS,
	Carrier.ECAN,
	Carrier.SEVEN_ELEVEN,
	Carrier.FAMILY_MART,
	Carrier.HILIFE,
	Carrier.OK_MART,
	Carrier.OTHER,
];

export function formatOrderTime(time: Timestamp | undefined): string {
	return time ? formatTaipeiDateTime(timestampDate(time)) : "";
}

export function orderStatusText(ut: UiText, status: OrderStatus): string {
	return optionalText(ut, orderingOrderStatus(status)) ?? ut(commonUnknown());
}

export function carrierText(
	ut: UiText,
	shipment: Pick<OrderShipment, "carrier" | "carrierName">,
): string {
	if (shipment.carrier === Carrier.OTHER && shipment.carrierName) {
		return shipment.carrierName;
	}
	return (
		optionalText(ut, orderingCarrier(shipment.carrier)) ?? ut(commonUnknown())
	);
}

export function addressText(address: PostalAddress | undefined): string {
	if (!address) return "";
	return formatAddress(address.locality, address.addressLines.join(" "));
}

export function refundStateText(ut: UiText, refund: OrderRefund): string {
	return (
		optionalText(ut, orderingOrderRefundState(refund.state)) ??
		ut(commonUnknown())
	);
}

export function refundDetailText(ut: UiText, refund: OrderRefund): string {
	switch (refund.state) {
		case OrderRefundState.REFUNDED:
			return ut(
				orderingOrderRefundRefundedAmount({
					amount: formatOrderMoney(refund.amount),
				}),
			);
		case OrderRefundState.NOT_COMPLETED:
			return ut(orderingOrderRefundNotCompletedNotice());
		default:
			return refundStateText(ut, refund);
	}
}

export function refundLines(
	ut: UiText,
	refund: OrderRefund | undefined,
	note: string,
): string[] {
	return [
		...(refund ? [refundDetailText(ut, refund)] : []),
		...(note ? [ut(orderingOrderRefundSellerNote({ reason: note }))] : []),
	];
}

export function refundBadgeStatus(refund: OrderRefund): OrderStatus {
	switch (refund.state) {
		case OrderRefundState.REFUNDED:
			return OrderStatus.COMPLETED;
		case OrderRefundState.NOT_COMPLETED:
		case OrderRefundState.REVOKED:
			return OrderStatus.CANCELLED;
		default:
			return OrderStatus.PENDING_PAYMENT;
	}
}
