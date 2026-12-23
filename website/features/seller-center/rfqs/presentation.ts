import type {
	DeliveryArea,
	SellerFacingRfq,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { countyByCode, formatAddress, townByCode } from "@hawkr/twaddr/lookup";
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
	if (area.regionCode === "TW") {
		if (townByCode(area.locality)) return formatAddress(area.locality, "");
		const county = countyByCode(area.administrativeArea)?.name;
		if (county) return county;
	}
	const country = area.regionCode
		? new Intl.DisplayNames([locale], { type: "region" }).of(area.regionCode)
		: "";
	return [country, area.administrativeArea, area.locality]
		.filter(Boolean)
		.join(" ");
}

export function itemTitle(payload: SellerFacingRfq | undefined): string {
	return payload?.item || payload?.itemLabel || "";
}
