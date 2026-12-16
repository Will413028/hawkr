function positiveAmount(raw?: string | number | bigint | null): number | null {
	if (raw == null) return null;
	const n = typeof raw === "number" ? raw : Number(raw);
	if (!Number.isFinite(n) || n <= 0) return null;
	return n;
}

export function formatProductPriceRange(
	min?: string | number | bigint | null,
	max?: string | number | bigint | null,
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
