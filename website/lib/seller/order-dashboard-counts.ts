export function formatNullableCount(value: number | null): string {
	return value == null ? "—" : value.toLocaleString();
}
