import { type AppLocale, defaultLocale } from "../intl/locales";

export const PRIVATE_PREFIXES = [
	"/account",
	"/seller-center",
	"/seller/measures",
	"/seller/payouts",
	"/seller/inquiries",
	"/checkout",
	"/cart",
	"/payment",
	"/login",
	"/register",
	"/search",
	"/orders",
] as const;

export function isPrivatePath(pathname: string): boolean {
	return PRIVATE_PREFIXES.some(
		(prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
	);
}

export const UGC_PREFIXES = ["/products", "/sellers", "/feed"] as const;

export function isUgcPath(pathname: string): boolean {
	return UGC_PREFIXES.some(
		(prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
	);
}

export function isLocaleNoindex(pathname: string, locale: AppLocale): boolean {
	return locale !== defaultLocale && isUgcPath(pathname);
}

export function isIndexable(
	pathname: string,
	locale: AppLocale = defaultLocale,
): boolean {
	return !isPrivatePath(pathname) && !isLocaleNoindex(pathname, locale);
}

export const INDEXABLE_STATIC_ROUTES = [
	"/",
	"/market/products",
	"/feed",
	"/faq",
	"/seller",
	"/seller/pricing",
	"/seller-guide",
	"/about",
	"/contact",
	"/privacy",
	"/terms",
	"/return-policy",
	"/user-policy",
	"/seller-terms",
] as const;
