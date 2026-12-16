import { stripLocale } from "@/lib/intl/paths";

export type FooterPerspective = "buyer" | "seller";
export type FooterActiveRole = FooterPerspective | null | undefined;

const SELLER_CENTER_ROOT = "/seller-center";
const BUYER_STOREFRONT_PREVIEW_ROOT = "/seller-center/preview";

function isRouteWithin(pathname: string, routeRoot: string): boolean {
	return pathname === routeRoot || pathname.startsWith(`${routeRoot}/`);
}

export function footerPerspectiveForPathname(
	rawPathname: string | null | undefined,
	activeRole?: FooterActiveRole,
): FooterPerspective {
	if (!rawPathname) return activeRole === "seller" ? "seller" : "buyer";
	const pathname = stripLocale(rawPathname);

	const isSellerCenter = isRouteWithin(pathname, SELLER_CENTER_ROOT);
	const isBuyerStorefrontPreview = isRouteWithin(
		pathname,
		BUYER_STOREFRONT_PREVIEW_ROOT,
	);

	if (isBuyerStorefrontPreview) return "buyer";
	if (isSellerCenter) return "seller";
	return activeRole === "seller" ? "seller" : "buyer";
}
