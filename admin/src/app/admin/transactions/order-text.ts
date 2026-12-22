import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import {
	Carrier,
	type OrderCancellationReason,
	type OrderCancellationRole,
	type OrderShipment,
	type OrderSource,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	commonUnit,
	orderingCarrier,
	orderingOrderCancellationReason,
	orderingOrderCancellationRole,
	orderingOrderSource,
	orderingOrderStatus,
} from "@hawkr/ui-text/keys";
import type { BadgeVariant } from "@/components/UI";
import { formatDateTime } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";

export const orderStatusText = (status: OrderStatus) =>
	staffTextOrUnknown(orderingOrderStatus(status));

export const orderSourceText = (source: OrderSource) =>
	staffTextOrUnknown(orderingOrderSource(source));

export const cancellationRoleText = (role: OrderCancellationRole) =>
	staffTextOrUnknown(orderingOrderCancellationRole(role));

export const cancellationReasonText = (reason: OrderCancellationReason) =>
	staffTextOrUnknown(orderingOrderCancellationReason(reason));

export function orderStatusVariant(status: OrderStatus): BadgeVariant {
	switch (status) {
		case OrderStatus.PENDING_PAYMENT:
		case OrderStatus.PAID:
			return "warning";
		case OrderStatus.SHIPPED:
			return "info";
		case OrderStatus.COMPLETED:
			return "success";
		default:
			return "gray";
	}
}

export function quantityText(quantity: number, unit: Unit | undefined): string {
	return unit === undefined
		? String(quantity)
		: `${quantity} ${staffTextOrUnknown(commonUnit(unit))}`;
}

export function carrierText(shipment: OrderShipment): string {
	return shipment.carrier === Carrier.OTHER && shipment.carrierName
		? shipment.carrierName
		: staffTextOrUnknown(orderingCarrier(shipment.carrier));
}

export function timeText(ts: Timestamp | undefined): string {
	return ts ? formatDateTime(timestampDate(ts)) : "—";
}
