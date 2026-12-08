import type {
	DelegatedProductDetail,
	DelegatedProductShippingMethod,
} from "./repo";

function dedupeKey(method: DelegatedProductShippingMethod): string {
	return [method.type, method.freeThreshold, method.feePayer].join("|");
}

export function delegatedPreviewProduct(
	detail: DelegatedProductDetail,
	storeId: string,
): Record<string, unknown> {
	const methods: DelegatedProductShippingMethod[] = [];
	const seen = new Set<string>();
	for (const sku of detail.skus) {
		for (const method of sku.shippingMethods) {
			const key = dedupeKey(method);
			if (seen.has(key)) continue;
			seen.add(key);
			methods.push(method);
		}
	}

	return {
		name: detail.name,
		origin: detail.origin,
		categoryName: detail.categoryName,
		description: detail.description,
		hashtags: detail.hashtags,
		imageKeys: detail.images.map((image) => image.imageKey).filter(Boolean),
		skus: detail.skus.map((sku) => ({
			id: sku.skuId,
			skuName: sku.spec,
			price: sku.price,
			salePrice: sku.salePrice,
			stockQty: sku.stockQty,
			unit: sku.unit,
		})),
		shippingMethods: methods,
		purchasable: detail.purchasable,
		publicationState: detail.publicationState,
		storeId,
	};
}
