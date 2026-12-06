export function resolveDeliveryTemp(
	intersection: readonly string[] | null,
): string | null {
	return intersection?.length === 1 ? intersection[0] : null;
}
