export function productRowActionLabel(canWrite: boolean): "檢視" | "編輯" {
	return canWrite ? "編輯" : "檢視";
}

export function productRowActionHint(canWrite: boolean): string | undefined {
	return canWrite ? undefined : "本工作階段沒有核發商品編輯權限，只能檢視";
}
