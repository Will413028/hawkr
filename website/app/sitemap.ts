import * as Sentry from "@sentry/nextjs";
import type { MetadataRoute } from "next";
import { getCachedSitemapStores } from "@/lib/api/cached";
import { type AppLocale, publishedFor, type Surface } from "@/lib/intl/locales";
import { surfaceOfPath } from "@/lib/intl/paths";
import type { StoreSitemapRow } from "@/lib/seller/list-stores";
import { INDEXABLE_STATIC_ROUTES, isIndexable } from "@/lib/seo/indexability";
import { absoluteUrl, languageAlternates, sellerPath } from "@/lib/seo/urls";

export function staticSitemapEntries(
	published: (surface: Surface) => readonly AppLocale[] = publishedFor,
): MetadataRoute.Sitemap {
	return INDEXABLE_STATIC_ROUTES.flatMap((route) => {
		const locales = published(surfaceOfPath(route));
		const languages = languageAlternates(route, locales);
		return locales
			.filter((locale) => isIndexable(route, locale))
			.map((locale) => ({
				url: absoluteUrl(route, locale),
				changeFrequency: "daily" as const,
				priority: route === "/" ? 1 : 0.7,
				...(languages ? { alternates: { languages } } : {}),
			}));
	});
}

export const SITEMAP_SHARD_THRESHOLD = 45_000;

export function storeSitemapEntries(
	stores: readonly StoreSitemapRow[],
	published: (surface: Surface) => readonly AppLocale[] = publishedFor,
): MetadataRoute.Sitemap {
	return stores.flatMap((store) => {
		const path = sellerPath(store.storeCode);
		if (path === "") return [];
		const locales = published(surfaceOfPath(path));
		const languages = languageAlternates(path, locales);
		return locales
			.filter((locale) => isIndexable(path, locale))
			.map((locale) => ({
				url: absoluteUrl(path, locale),
				...(store.updatedAtMs !== undefined
					? { lastModified: new Date(store.updatedAtMs) }
					: {}),
				changeFrequency: "daily" as const,
				priority: 0.6,
				...(languages ? { alternates: { languages } } : {}),
			}));
	});
}

export function reportSitemapSize(
	total: number,
	report: (message: string) => void = (m) => {
		Sentry.captureMessage(m, "error");
	},
): void {
	if (total > SITEMAP_SHARD_THRESHOLD) {
		report(
			`sitemap has ${total} URLs, over ${SITEMAP_SHARD_THRESHOLD}: shard it with generateSitemaps`,
		);
	}
}

export async function loadSitemapStores(
	read: () => Promise<StoreSitemapRow[]> = getCachedSitemapStores,
	report: (err: unknown) => void = (err) => {
		Sentry.captureException(err);
	},
): Promise<StoreSitemapRow[]> {
	try {
		return await read();
	} catch (err) {
		if (process.env.NEXT_PHASE === "phase-production-build") {
			console.warn("[sitemap] stores unavailable during build:", err);
		} else {
			report(err);
		}
		return [];
	}
}

export function buildSitemap(
	stores: readonly StoreSitemapRow[],
	report?: (message: string) => void,
): MetadataRoute.Sitemap {
	const entries = [...staticSitemapEntries(), ...storeSitemapEntries(stores)];
	reportSitemapSize(entries.length, report);
	return entries;
}

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
	return buildSitemap(await loadSitemapStores());
}
