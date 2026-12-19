import {
	formatMoney,
	type MoneyValue,
	moneyToMinor,
} from "@hawkr/api/proto/money";

function positiveAmount(raw?: MoneyValue | null): MoneyValue | null {
	if (!raw) return null;
	return moneyToMinor(raw) > BigInt(0) ? raw : null;
}

export function formatProductPriceRange(
	min?: MoneyValue | null,
	max?: MoneyValue | null,
): string {
	const minN = positiveAmount(min);
	const maxN = positiveAmount(max);
	if (minN === null && maxN === null) return "--";
	if (minN === null || maxN === null) {
		return formatMoney((minN ?? maxN) as MoneyValue);
	}
	if (moneyToMinor(minN) === moneyToMinor(maxN)) return formatMoney(minN);
	return `${formatMoney(minN)} - ${formatMoney(maxN)}`;
}
