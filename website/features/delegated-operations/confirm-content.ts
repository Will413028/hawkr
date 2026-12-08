import { PRODUCT_STATUS_LABEL } from "@/lib/codemeta/enums";
import type { SellerMutationChange } from "@/lib/seller-data/scope";

export function targetStoreLabel(
	storeName: string | null | undefined,
	storeId: string | null | undefined,
): string {
	const name = (storeName ?? "").trim();
	if (name) return name;
	const id = (storeId ?? "").trim();
	return id ? `店家 ${id}` : "無法確認的店家";
}

export function shelfStatusChange(
	current: { status: string; statusLabel?: string },
	target: "4003" | "4004",
): SellerMutationChange {
	return {
		field: "發布狀態",
		before:
			current.statusLabel ||
			PRODUCT_STATUS_LABEL[current.status] ||
			current.status,
		after: PRODUCT_STATUS_LABEL[target] ?? target,
	};
}
