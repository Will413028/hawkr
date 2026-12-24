import type {
	DeliveryArea,
	SellerFacingRfq,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	formatArea,
	hasRegionDataset,
	regionName,
} from "@hawkr/twaddr/postal-address";
import { formatTaipeiDate } from "@/lib/date/taipei";

interface CalendarDate {
	year: number;
	month: number;
	day: number;
}

export function calendarDateText(date: CalendarDate | undefined): string {
	if (!date) return "";
	return formatTaipeiDate(`${date.year}-${date.month}-${date.day}`);
}

export function deliveryAreaText(
	area: DeliveryArea | undefined,
	locale: string,
): string {
	if (!area) return "";
	const text = formatArea(area, locale);
	if (text || !hasRegionDataset(area.regionCode)) return text;
	return [
		regionName(area.regionCode, locale),
		area.administrativeArea,
		area.locality,
	]
		.filter(Boolean)
		.join(" ");
}

export function itemTitle(payload: SellerFacingRfq | undefined): string {
	return payload?.item || payload?.itemLabel || "";
}
