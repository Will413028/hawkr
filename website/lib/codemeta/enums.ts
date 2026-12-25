export * from "./generated";

import {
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
