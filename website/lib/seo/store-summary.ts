import type { AppLocale } from "@/lib/intl/locales";
import { parseRating, parseReviewCount } from "@/lib/products/rating";
import type { PublicStoreView } from "@/lib/seller/public-store";
import { siteNameFor } from "@/lib/seo/metadata";
import {
	codePointLength,
	joinTitleSegments,
	MIN_STANDALONE_TEXT,
	truncateSummary,
} from "@/lib/seo/summary-rules";

export interface StoreSeoSource {
	name?: string | null;

	description?: string | null;

	county?: string | null;

	town?: string | null;
	ratingAverage?: unknown;
	reviewCount?: unknown;
}

export function storeSeoSource(
	store: Pick<
		PublicStoreView,
		| "name"
		| "description"
		| "city"
		| "district"
		| "ratingAverage"
		| "reviewCount"
	>,
): StoreSeoSource {
	return {
		name: store.name,
		description: store.description,
		county: store.city,
		town: store.district,
		ratingAverage: store.ratingAverage,
		reviewCount: store.reviewCount,
	};
}

function clean(value: string | null | undefined): string {
	return (value ?? "").replace(/\s+/g, " ").trim();
}

function location(source: StoreSeoSource): string {
	return `${clean(source.county)}${clean(source.town)}`;
}

export function storeSeoTitle(
	source: StoreSeoSource,
	locale: AppLocale,
): string {
	return joinTitleSegments([
		source.name,
		location(source),
		siteNameFor(locale),
	]);
}

export function storeSeoDescription(
	source: StoreSeoSource,
): string | undefined {
	const name = clean(source.name);
	const intro = clean(source.description);
	if (codePointLength(intro) >= MIN_STANDALONE_TEXT) {
		return truncateSummary(intro);
	}

	const facts: string[] = [];
	const place = location(source);
	if (place) facts.push(`位於 ${place}`);
	const rating = parseRating(source.ratingAverage);
	if (rating != null) {
		const count = parseReviewCount(source.reviewCount);
		facts.push(
			count > 0
				? `評分 ${rating.toFixed(1)}（${count} 則評價）`
				: `評分 ${rating.toFixed(1)}`,
		);
	}
	if (intro) facts.push(intro);

	if (!facts.length) return name || undefined;
	return truncateSummary(
		name ? `${name}｜${facts.join("｜")}` : facts.join("｜"),
	);
}
