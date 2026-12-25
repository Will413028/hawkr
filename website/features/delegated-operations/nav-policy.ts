import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import type { DelegatedCapability } from "./state/session";

export const DELEGATED_HIDDEN_HREFS: ReadonlySet<string> = new Set([
	"/seller-center/wallet",
	"/seller-center/preview",
	"/seller-center/notifications",
	"/seller/measures",
	"/seller/payouts",
	"/seller/inquiries",
	"/seller-center/blocked-buyers",
	"/seller-center/delegation-activity",
	"/seller-center/rfqs",
]);

export const DELEGATED_AREA_CAPABILITY: Record<
	string,
	DelegatedCapability | null
> = {
	"/seller-center/dashboard": null,
	"/seller-center/products": Capability.PRODUCTS_READ,
	"/seller-center/posts": Capability.POSTS_READ,
	"/seller-center/orders": Capability.ORDERS_READ,
	"/seller-center/me": Capability.STOREFRONT_READ,
};

const DELEGATED_AREA_SEGMENT: Record<string, string> = {
	"/seller-center/me": "storefront",
};

export function delegatedHref(sellerHref: string, sessionId: string): string {
	const path = sellerHref.split("?")[0];
	const segment =
		DELEGATED_AREA_SEGMENT[path] ?? path.replace(/^\/seller-center\/?/, "");
	const base = `/adm/${encodeURIComponent(sessionId)}`;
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
