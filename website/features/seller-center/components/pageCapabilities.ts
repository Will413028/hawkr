import {
	SellerCapability,
	SellerRequirement,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { capabilityStatus, type MyStore } from "@/lib/seller/store";

const C = SellerCapability;

interface PageRule {
	prefix: string;

	exact?: boolean;

	capability?: SellerCapability;
}

const PAGES: readonly PageRule[] = [
	{ prefix: "/seller-center", exact: true },
	{ prefix: "/seller-center/suspended" },
	{ prefix: "/seller-center/delegation-activity" },
	{ prefix: "/seller-center/dashboard", capability: C.MARKETING },
	{ prefix: "/seller-center/notifications", capability: C.NOTIFICATION },
	{ prefix: "/seller-center/preview", capability: C.STOREFRONT_WRITE },
	{ prefix: "/seller-center/orders", capability: C.ORDER_FULFILL },
	{ prefix: "/seller-center/products", capability: C.PRODUCT_MANAGE },
	{ prefix: "/seller-center/inventory", capability: C.PRODUCT_MANAGE },
	{
		prefix: "/seller-center/posts",
		exact: true,
		capability: C.CONTENT_CONTRACT,
	},
	{ prefix: "/seller-center/posts", capability: C.MARKETING },
	{ prefix: "/seller-center/blocked-buyers", capability: C.CONTENT_CONTRACT },
	{ prefix: "/seller-center/coupons", capability: C.MARKETING },
	{ prefix: "/seller-center/customers", capability: C.MARKETING },
	{ prefix: "/seller-center/messages", capability: C.CHAT_READ },
	{ prefix: "/seller-center/wallet", capability: C.STOREFRONT_WRITE },
	{ prefix: "/seller-center/invoices", capability: C.INVOICE_MANAGE },
	{
		prefix: "/seller-center/invoices/tax-status",
		capability: C.INVOICE_TAX_REMEDY,
	},
	{
		prefix: "/seller-center/invoices/self-issue-terms",
		capability: C.INVOICE_TAX_REMEDY,
	},
	{
		prefix: "/seller-center/invoices/appeals",
		capability: C.ORDER_FULFILL,
	},
	{ prefix: "/seller-center/me", exact: true, capability: C.ACCOUNT_CLOSE },
	{
		prefix: "/seller-center/me/shipping",
		capability: C.STOREFRONT_WRITE,
	},
	{
		prefix: "/seller-center/me/certifications",
		capability: C.STOREFRONT_WRITE,
	},
];

function matchPage(pathname: string): PageRule | undefined {
	let best: PageRule | undefined;
	for (const page of PAGES) {
		const matches =
			pathname === page.prefix ||
			(!page.exact && pathname.startsWith(`${page.prefix}/`));
		if (!matches) continue;
		if (
			!best ||
			page.prefix.length > best.prefix.length ||
			(page.prefix.length === best.prefix.length && page.exact && !best.exact)
		) {
			best = page;
		}
	}
	return best;
}

export function isDeclaredPage(pathname: string): boolean {
	return matchPage(pathname) !== undefined;
}

export function capabilityOfPage(
	pathname: string,
): SellerCapability | undefined {
	return matchPage(pathname)?.capability;
}

export function isPageAvailable(
	pathname: string,
	capabilities: readonly SellerCapability[],
): boolean {
	const page = matchPage(pathname);
	if (!page) return false;
	return (
		page.capability === undefined || capabilities.includes(page.capability)
	);
}

const NOTICE_REQUIREMENTS: readonly SellerRequirement[] = [
	SellerRequirement.NOT_SUSPENDED,
	SellerRequirement.NOT_PENDING_DELETION,
	SellerRequirement.STORE_ACTIVE,
];

export function isBlockedByCapabilities(
	my: MyStore | null | undefined,
	pathname: string,
): boolean {
	const capability = capabilityOfPage(pathname);
	if (capability === undefined) return false;
	const status = capabilityStatus(my, capability);
	if (!status || status.active) return false;
	return status.missing.some((requirement) =>
		NOTICE_REQUIREMENTS.includes(requirement),
	);
}
