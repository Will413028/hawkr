import type { ProductDescription } from "@/lib/products/seller-repo";
import type { DelegatedProductDetail } from "./repo";

export interface DelegatedSkuDraft {
	spec: string;
	price: string;
	salePrice: string;
	stockQty: string;
	unit: string;
}

export interface DelegatedProductFormDraft {
	name: string;

	categoryId: string;
	origin: string;
	description: ProductDescription;

	skus: Record<string, DelegatedSkuDraft>;
}

export function draftFromDetail(
	detail: DelegatedProductDetail,
): DelegatedProductFormDraft {
	const skus: Record<string, DelegatedSkuDraft> = {};
	for (const sku of detail.skus) {
		skus[sku.skuId] = {
			spec: sku.spec,
			price: sku.price,
			salePrice: sku.salePrice,
			stockQty: sku.stockQty,
			unit: sku.unit,
		};
	}
	return {
		name: detail.name,
		categoryId: detail.categoryId,
		origin: detail.origin,
		description: detail.description,
		skus,
	};
}

export function keepMyEdits(
	latest: DelegatedProductDetail,
	mine: DelegatedProductFormDraft,
): DelegatedProductFormDraft {
	const base = draftFromDetail(latest);
	const skus: Record<string, DelegatedSkuDraft> = {};
	for (const sku of latest.skus) {
		skus[sku.skuId] = mine.skus[sku.skuId] ?? base.skus[sku.skuId];
	}
	return {
		name: mine.name,
		categoryId: mine.categoryId || base.categoryId,
		origin: mine.origin,
		description: mine.description,
		skus,
	};
}
