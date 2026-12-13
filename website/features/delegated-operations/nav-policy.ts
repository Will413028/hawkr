import type { DelegatedCapability } from "./state/session";

export const DELEGATED_HIDDEN_HREFS: ReadonlySet<string> = new Set([
	"/seller-center/wallet",
	"/seller-center/preview",
	"/seller-center/invoices",
	"/seller-center/notifications",
	"/seller/measures",
	"/seller/inquiries",
	"/seller-center/blocked-buyers",
	"/seller-center/delegation-activity",
]);

export const DELEGATED_AREA_CAPABILITY: Record<
	string,
	DelegatedCapability | null
> = {
	"/seller-center/dashboard": null,
	"/seller-center/orders": "orders.read",
	"/seller-center/products": "products.read",
	"/seller-center/posts": "posts.read",
	"/seller-center/me": "storefront.read",
};

const DELEGATED_AREA_SEGMENT: Record<string, string> = {
	"/seller-center/me": "storefront",
};

export function delegatedHref(sellerHref: string, storeId: string): string {
	const path = sellerHref.split("?")[0];
	const segment =
		DELEGATED_AREA_SEGMENT[path] ?? path.replace(/^\/seller-center\/?/, "");
	const base = `/adm/${encodeURIComponent(storeId)}`;
	return segment ? `${base}/${segment}` : base;
}

export function delegatedAreaOperable(
	sellerHref: string,
	capabilities: readonly DelegatedCapability[],
): boolean {
	const path = sellerHref.split("?")[0];
	if (!(path in DELEGATED_AREA_CAPABILITY)) return false;
	const required = DELEGATED_AREA_CAPABILITY[path];
	return required === null || capabilities.includes(required);
}

export function isDelegatedHiddenHref(sellerHref: string): boolean {
	return DELEGATED_HIDDEN_HREFS.has(sellerHref.split("?")[0]);
}
