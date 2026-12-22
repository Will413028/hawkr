import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { PostalAddress } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import {
	Carrier,
	type OrderShipment,
	type OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import type { MoneyValue } from "@hawkr/api/proto/money";
import { formatAddress } from "@hawkr/twaddr/lookup";
import {
	commonUnknown,
	orderingCarrier,
	orderingOrderStatus,
} from "@hawkr/ui-text/keys";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import { minorNumber } from "@/lib/money/minor-units";

export function formatOrderMoney(money: MoneyValue | undefined): string {
	return `NT$ ${minorNumber(money).toLocaleString("zh-TW")}`;
}

export function formatOrderTime(time: Timestamp | undefined): string {
	return time ? formatTaipeiDateTime(timestampDate(time)) : "";
}

export function orderStatusText(ut: UiText, status: OrderStatus): string {
	return optionalText(ut, orderingOrderStatus(status)) ?? ut(commonUnknown());
}

export function carrierText(ut: UiText, shipment: OrderShipment): string {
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
