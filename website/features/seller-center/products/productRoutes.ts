export interface ProductRoutes {
	newHref: string;
	editHref: (productId: string) => string;
	previewHref: ((productId: string) => string) | null;
}

export function productRoutes(workspaceBase: string | null): ProductRoutes {
	const root =
		workspaceBase === null
			? "/seller-center/products"
			: `${workspaceBase}/products`;
	return {
		newHref: `${root}/new`,
		editHref: (productId) => `${root}/${encodeURIComponent(productId)}/edit`,
		previewHref:
			workspaceBase === null
				? null
				: (productId) => `${root}/${encodeURIComponent(productId)}/preview`,
	};
}
