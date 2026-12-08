export interface SellerOrderTabCounts {
	pending: number | null;
	in_transit: number | null;

	completed: number | null;
	aftersale: number | null;
}

export function formatNullableCount(value: number | null): string {
	return value == null ? "—" : value.toLocaleString();
}
