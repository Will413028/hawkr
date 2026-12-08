import type { Metadata } from "next";
import { getEnv } from "@/lib/config/env";
import { type AppLocale, defaultLocale, isAppLocale } from "@/lib/intl/locales";
import { buildImageUrl } from "@/lib/media/cdn";
import { joinTitleSegments } from "./summary-rules";
import { absoluteUrl, languageAlternates, siteUrl } from "./urls";

interface SiteIdentity {
	name: string;
	defaultTitle: string;
	description: string;
}

const ZH_TW_IDENTITY: SiteIdentity = {
	name: "Hawkr",
	defaultTitle: "Hawkr — 在地職人的市集",
	description:
		"在地小農與職人的生鮮市集，當季蔬果、海鮮、肉品產地直送。帶你看見產地的日常，遇見每一天的新鮮。",
};

const EN_IDENTITY: SiteIdentity = {
	name: "Hawkr",
	defaultTitle: "Hawkr — A marketplace for local artisans",
	description: ZH_TW_IDENTITY.description,
};

const SITE_IDENTITY: Record<AppLocale, SiteIdentity> = {
	"zh-TW": ZH_TW_IDENTITY,
	en: EN_IDENTITY,
};

function siteIdentity(locale: AppLocale): SiteIdentity {
	return SITE_IDENTITY[locale];
}

export function siteNameFor(locale: AppLocale): string {
	return siteIdentity(locale).name;
}

export function defaultTitleFor(locale: AppLocale): string {
	return siteIdentity(locale).defaultTitle;
}

export const SITE_NAME = ZH_TW_IDENTITY.name;

const OG_LOCALE: Record<AppLocale, string> = { "zh-TW": "zh_TW", en: "en_US" };

export function localeFromParam(raw: string): AppLocale {
	return isAppLocale(raw) ? raw : defaultLocale;
}

export const SOCIAL_IMAGE_PATH = "/opengraph-image";

export function socialImages(image?: string | null): { url: string }[] {
	return [{ url: image?.trim() || SOCIAL_IMAGE_PATH }];
}

function rootSocialImage(alt: string) {
	return {
		...socialImages()[0],
		width: 1200,
		height: 630,
		type: "image/png",
		alt,
	};
}

export interface SellerSocialImageSource {
	coverImage?: string | null;

	logo_url?: string | null;
}

export function sellerSocialImage(seller: SellerSocialImageSource): string {
	const cover = seller.coverImage?.trim();
	if (cover) return buildImageUrl(cover, "banner");
	return buildImageUrl(seller.logo_url, "avatar");
}

export function buildRootMetadata(
	locale: AppLocale,
	options: { shareImage?: boolean } = {},
): Metadata {
	const indexable = getEnv().seoIndexable;
	const url = siteUrl();
	const identity = siteIdentity(locale);
	return {
		metadataBase: new URL(url),
		title: {
			template: `%s | ${identity.name}`,
			default: identity.defaultTitle,
		},
		description: identity.description,
		applicationName: identity.name,
		openGraph: {
			type: "website",
			siteName: identity.name,
			locale: OG_LOCALE[locale],
			url: absoluteUrl("/", locale),
			...(options.shareImage === false
				? {}
				: { images: [rootSocialImage(identity.defaultTitle)] }),
		},
		twitter: { card: "summary_large_image" },
		robots: indexable
			? { index: true, follow: true }
			: { index: false, follow: false },
	};
}

export function noindexMetadata(): Metadata {
	return { robots: { index: false, follow: true } };
}

export function productSeoTitle(
	input: {
		name?: string | null;
		sellerName?: string | null;
	},
	locale: AppLocale,
): string {
	return joinTitleSegments([input.name, input.sellerName, siteNameFor(locale)]);
}

export function buildPageMetadata(input: {
	title: string | { absolute: string };
	description: string;

	path: string;

	locale: AppLocale;

	image?: string;
	ogType?: "website" | "article" | "profile";
}): Metadata {
	const canonical = absoluteUrl(input.path, input.locale);
	const languages = languageAlternates(input.path);
	const ogTitle =
		typeof input.title === "string" ? input.title : input.title.absolute;
	return {
		title: input.title,
		description: input.description,
		alternates: { canonical, ...(languages ? { languages } : {}) },
		openGraph: {
			type: input.ogType ?? "website",
			siteName: siteIdentity(input.locale).name,
			locale: OG_LOCALE[input.locale],
			url: canonical,
			title: ogTitle,
			description: input.description,
			images: socialImages(input.image),
		},
	};
}

export function pageMetadata(
	input: Omit<Parameters<typeof buildPageMetadata>[0], "locale">,
	overrides: Metadata = {},
) {
	return async ({
		params,
	}: {
		params: Promise<{ locale: string }>;
	}): Promise<Metadata> => ({
		...buildPageMetadata({
			...input,
			locale: localeFromParam((await params).locale),
		}),
		...overrides,
	});
}
