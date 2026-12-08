export function delegatedProductsSubtitle(
	canWrite: boolean,
	canPublish: boolean,
): string {
	if (canWrite && canPublish) return "本工作階段可編輯與發布商品";
	if (canWrite) return "本工作階段可編輯商品，不可上架或下架";
	if (canPublish) return "本工作階段可上架或下架商品，不可編輯內容";
	return "本工作階段僅可檢視商品";
}

export function productRowActionLabel(
	canWrite: boolean,
	shelfActive: boolean,
): "檢視" | "編輯" {
	return canWrite && !shelfActive ? "編輯" : "檢視";
}

export function productRowActionHint(
	canWrite: boolean,
	shelfActive: boolean,
): string | undefined {
	if (!canWrite) return "本工作階段沒有核發商品編輯權限，只能檢視";
	if (shelfActive) return "上架中無法編輯內容，請先下架";
	return undefined;
}
