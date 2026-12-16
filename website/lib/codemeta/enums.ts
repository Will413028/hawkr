export * from "./generated";

import {
	SHIPPING_METHOD_LABEL,
	ShippingMethod,
	type ShippingMethodValue,
	WEIGHT_UNIT_LABEL,
	WeightUnit,
	type WeightUnitValue,
} from "./generated";

const WEIGHT_LABEL_TO_CODE: Record<string, WeightUnitValue> = {
	公斤: "3301",
	台斤: "3302",
	公克: "3303",
};

export function formatUnitLabel(raw?: string | null): string {
	const v = (raw ?? "").trim();
	return WEIGHT_UNIT_LABEL[v as WeightUnitValue] ?? v;
}

export function coerceWeightUnitCode(raw?: string | null): WeightUnitValue {
	const v = (raw ?? "").trim();
	if (v in WEIGHT_UNIT_LABEL) return v as WeightUnitValue;
	return WEIGHT_LABEL_TO_CODE[v] ?? WeightUnit.KG;
}

export const SellerCancelReason = {
	FORCE_MAJEURE: "9201",
	OUT_OF_STOCK: "9202",
	QUALITY_ISSUE: "9203",
	OTHER: "9299",
} as const;
export type SellerCancelReasonCode = keyof typeof SellerCancelReason;
export type SellerCancelReasonValue =
	(typeof SellerCancelReason)[SellerCancelReasonCode];

export const SELLER_CANCEL_REASON_LABEL: Record<
	SellerCancelReasonValue,
	string
> = {
	"9201": "天災因素無法配送",
	"9202": "商品缺貨",
	"9203": "商品品質問題",
	"9299": "其他原因",
};

export const AfterSaleEvidenceType = {
	PHOTO: "8601",

	INSPECTION_PHOTO: "8602",
} as const;
export type AfterSaleEvidenceTypeCode = keyof typeof AfterSaleEvidenceType;
export type AfterSaleEvidenceTypeValue =
	(typeof AfterSaleEvidenceType)[AfterSaleEvidenceTypeCode];

export function normalizeShippingMethod(
	raw?: string | null,
): ShippingMethodValue | undefined {
	const v = (raw ?? "").trim();
	if (!v) return undefined;
	const allowed = new Set<string>(Object.values(ShippingMethod));
	if (allowed.has(v)) return v as ShippingMethodValue;
	switch (v.toUpperCase().replace(/[\s-]/g, "_")) {
		case "TAQBIN":
		case "TCAT":
		case "HOME_DELIVERY":
		case "HOME":
		case "宅配":
			return ShippingMethod.TAQBIN;
		case "SEVEN_ELEVEN_STORE_PICKUP":
		case "SEVEN_ELEVEN":
		case "CVS_7_11":
		case "STORE_PICKUP":
			return ShippingMethod.SEVEN_ELEVEN_STORE_PICKUP;
		default:
			return undefined;
	}
}

export function formatShippingMethodLabel(raw?: string | null): string {
	const v = (raw ?? "").trim();
	if (!v) return "—";
	const code = normalizeShippingMethod(v);
	if (code) return SHIPPING_METHOD_LABEL[code] ?? v;
	return SHIPPING_METHOD_LABEL[v] ?? v;
}
