export interface ProductRoutes {
	newHref: string;
	editHref: (productId: string) => string;
	previewHref: ((productId: string) => string) | null;
}

export function productRoutes(ownerStoreId: string | null): ProductRoutes {
	const root =
		ownerStoreId === null
			? "/seller-center/products"
			: `/adm/${encodeURIComponent(ownerStoreId)}/products`;
	return {
		newHref: `${root}/new`,
		editHref: (productId) => `${root}/${encodeURIComponent(productId)}/edit`,
		previewHref:
			ownerStoreId === null
				? null
				: (productId) => `${root}/${encodeURIComponent(productId)}/preview`,
	};
}
