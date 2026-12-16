export function targetStoreLabel(
	storeName: string | null | undefined,
	storeId: string | null | undefined,
): string {
	const name = (storeName ?? "").trim();
	if (name) return name;
	const id = (storeId ?? "").trim();
	return id ? `店家 ${id}` : "無法確認的店家";
}
