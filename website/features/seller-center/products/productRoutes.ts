import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import type { SellerDataScope } from "@/lib/seller-data/scope";

export interface ProductRoutes {
	newHref: string;
	editHref: (productId: string) => string;
	previewHref: ((productId: string) => string) | null;
}

export function productRoutes({
	workspaceBase,
	hasCapability,
}: Pick<SellerDataScope, "workspaceBase" | "hasCapability">): ProductRoutes {
	const root = `${workspaceBase}/products`;
	return {
		newHref: `${root}/new`,
		editHref: (productId) => `${root}/${encodeURIComponent(productId)}/edit`,
		previewHref:
			hasCapability(Capability.PRODUCTS_READ) &&
			!hasCapability("products.public_link")
				? (productId) => `${root}/${encodeURIComponent(productId)}/preview`
				: null,
	};
}
