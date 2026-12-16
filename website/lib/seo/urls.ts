import { getEnv } from "@/lib/config/env";
import {
	type AppLocale,
	defaultLocale,
	publishedFor,
} from "@/lib/intl/locales";
import { surfaceOfPath, withLocale } from "@/lib/intl/paths";
import { isPrivatePath, isUgcPath } from "./indexability";

export function siteUrl(): string {
	return getEnv().webOrigin.replace(/\/$/, "");
}

export function absoluteUrl(path: string, locale: AppLocale): string {
	if (!path.startsWith("/")) {
		throw new Error(`absoluteUrl: path must start with "/" (got "${path}")`);
	}
	const localized = withLocale(path, locale);
	if (localized === "/") {
		return siteUrl();
	}
	return `${siteUrl()}${localized}`;
}

export function languageAlternates(
	path: string,
	published: readonly AppLocale[] = publishedFor(surfaceOfPath(path)),
): Record<string, string> | undefined {
	if (published.length < 2 || isPrivatePath(path) || isUgcPath(path)) {
		return undefined;
	}
	return {
		...Object.fromEntries(
			published.map((locale) => [locale, absoluteUrl(path, locale)]),
		),
		"x-default": absoluteUrl(path, defaultLocale),
	};
}

export function productUrl(id: string, locale: AppLocale): string {
	return absoluteUrl(`/products/${id}`, locale);
}

export function sellerUrl(id: string, locale: AppLocale, tail = ""): string {
	return absoluteUrl(`/sellers/${id}${tail}`, locale);
}

export function sellerCardUrl(id: string, locale: AppLocale): string {
	return sellerUrl(id, locale, "/card");
}

export function sellerCanonicalUrl(
	seller: { storeCode?: unknown } | null | undefined,
	id: string,
	locale: AppLocale,
	tail = "",
): string {
	const raw = seller?.storeCode;
	const code =
		typeof raw === "string" || typeof raw === "number"
			? String(raw).trim()
			: "";
	return sellerUrl(code || id, locale, tail);
}

export function sellerPath(
	storeCode: string | number | null | undefined,
	tail = "",
): string {
	const segment = String(storeCode ?? "").trim();
	if (!segment) return "";
	return `/sellers/${encodeURIComponent(segment)}${tail}`;
}

export function sellerCardPath(
	storeCode: string | number | null | undefined,
): string {
	return sellerPath(storeCode, "/card");
}
