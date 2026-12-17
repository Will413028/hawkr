import { type MoneyValue, moneyToNumber } from "@hawkr/api/proto/money";

function positiveAmount(raw?: MoneyValue | null): number | null {
	if (!raw) return null;
	const n = moneyToNumber(raw);
	return n > 0 ? n : null;
}

export function formatProductPriceRange(
	min?: MoneyValue | null,
	max?: MoneyValue | null,
): string {
	const minN = positiveAmount(min);
	const maxN = positiveAmount(max);
	if (minN === null && maxN === null) return "--";
	if (minN === null || maxN === null) {
		return `NT$ ${(minN ?? maxN)?.toLocaleString()}`;
	}
	if (minN === maxN) return `NT$ ${minN.toLocaleString()}`;
	return `NT$ ${minN.toLocaleString()} - NT$ ${maxN.toLocaleString()}`;
}
