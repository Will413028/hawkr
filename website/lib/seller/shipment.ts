import { normalizeShippingMethod, ShippingMethod } from "@/lib/codemeta/enums";

const TCAT_CALLED_STATUS = "210";

interface ShipmentLike {
	method?: string;
	shipmentStatus?: string;
}

function isTaqbinMethod(method: string | undefined): boolean {
	return normalizeShippingMethod(method) === ShippingMethod.TAQBIN;
}

export function isTcatCalled(shipping: ShipmentLike | undefined): boolean {
	if (!shipping) return false;
	return (
		isTaqbinMethod(shipping.method) &&
		shipping.shipmentStatus === TCAT_CALLED_STATUS
	);
}

export const TCAT_BRANCH_LOOKUP_URL =
	"https://www.t-cat.com.tw/consign/info.aspx";

export interface ShipmentErrorGuidance {
	cause: string;
	steps: string[];
	links: { label: string; href: string }[];
}

export function shipmentErrorGuidance(outcome: {
	message?: string | null;
}): ShipmentErrorGuidance | null {
	const text = outcome.message ?? "";
	const isAddressOutOfRange = /簽約|可收貨範圍|收貨範圍|收件範圍|站所/.test(
		text,
	);
	if (isAddressOutOfRange) {
		return {
			cause:
				"通常代表商店的寄件地址有誤，或該地址不在黑貓宅配的簽約收件範圍內。",
			steps: [
				"寄件地址於開通時鎖定，如需確認或修改，請自行聯繫 PayUni 客服協助。",
				"若無法即時修改、又想盡快出貨，可直接聯繫鄰近的黑貓營業所安排取件。",
				"也可透過黑貓官網或手機 App 自行預約取件。",
			],
			links: [{ label: "查詢黑貓營業所", href: TCAT_BRANCH_LOOKUP_URL }],
		};
	}
	return null;
}
