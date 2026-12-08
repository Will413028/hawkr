import { Code, ConnectError } from "@connectrpc/connect";
import * as Sentry from "@sentry/nextjs";
import { cacheLife, cacheTag } from "next/cache";
import { getProduct, listCategories } from "@/lib/catalog/public";
import { getEnv } from "@/lib/config/env";
import { fetchRecommendedStores } from "@/lib/discovery/recommended";
import { type AppLocale, defaultLocale } from "@/lib/intl/locales";
import type { ProductRecord } from "@/lib/market/listFilters";
import {
	fetchPostsPage,
	fetchTrendingPosts,
	fetchTrendingPostTags,
} from "@/lib/posts/repo";
import {
	fetchProductReviewStats,
	fetchProductReviewsPage,
	fetchStoreReviewStats,
	fetchStoreReviewsPage,
	type ReviewPage,
	type ReviewStats,
} from "@/lib/reviews/repo";
import { fetchPopularHashtags } from "@/lib/search/repo";
import { fetchAllStoresForSitemap } from "@/lib/seller/list-stores";
import { fetchPublicStore } from "@/lib/seller/public-store";
import { PUBLIC_CACHE_TAGS, productTag, sellerTag } from "@/lib/seo/tags";
import { fetchHotProducts, fetchProducts, fetchSellerProducts } from "./index";
import { prerenderSafe } from "./prerender";

export const CACHE_TTL = {
	COMMERCE_LIVE: 300,

	SELLER_PROFILE: 1_800,

	DISCOVERY: 900,

	REVIEWS: 900,

	TAXONOMY: 21_600,
} as const;

type CacheMissMeta = { key?: string[]; endpoint?: string };

function upstreamSignal(): AbortSignal {
	return AbortSignal.timeout(getEnv().apiTimeoutMs);
}

export function applyCacheTier(tier: keyof typeof CACHE_TTL): void {
	cacheLife({ revalidate: CACHE_TTL[tier] });
}

const BUILD_READ_FAILED = "buildReadFailed";
export type BuildReadFailed = { readonly [BUILD_READ_FAILED]: true };

function isBuildReadFailed(value: unknown): value is BuildReadFailed {
	return (
		typeof value === "object" &&
		value !== null &&
		BUILD_READ_FAILED in value &&
		(value as Record<string, unknown>)[BUILD_READ_FAILED] === true
	);
}

export async function fillFetch<T>(
	label: string,
	fn: () => Promise<T>,
	meta?: CacheMissMeta,
): Promise<T | BuildReadFailed> {
	try {
		return await timedFetch(label, fn, meta);
	} catch (error) {
		if (process.env.NEXT_PHASE !== "phase-production-build") throw error;
		console.warn(`[cache-fill] ${label} failed during build:`, error);
		cacheLife({ revalidate: 60 });
		return { [BUILD_READ_FAILED]: true };
	}
}

export function settled<T>(result: T | BuildReadFailed): T {
	if (isBuildReadFailed(result)) {
		throw new Error("upstream read failed while prerendering");
	}
	return result;
}

export async function timedFetch<T>(
	label: string,
	fn: () => Promise<T>,
	meta?: CacheMissMeta,
): Promise<T> {
	return Sentry.startSpan(
		{
			op: "cache.miss",
			name: label,
			attributes: {
				cache_label: label,
				...(meta?.key ? { cache_key: meta.key.join(":") } : {}),
				...(meta?.endpoint ? { upstream_endpoint: meta.endpoint } : {}),
			},
		},
		async () => {
			const startedAt = Date.now();
			try {
				return await fn();
			} finally {
				console.log(`[cache-miss] ${label} ${Date.now() - startedAt}ms`);
			}
		},
	);
}

export async function getCachedProduct(
	id: string,
	locale: AppLocale = defaultLocale,
) {
	return settled(await readProduct(id, locale));
}

export async function getCachedSellerReviewStats(id: string) {
	return settled(await readSellerReviewStats(id));
}

async function readProduct(id: string, locale: AppLocale) {
	"use cache";
	cacheTag(productTag(id));
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		"product",
		() => getProduct(id, { locale, signal: upstreamSignal() }),
		{
			key: ["product", id, locale],
			endpoint: "CatalogPublicService/GetProduct",
		},
	);
}

async function readStore(storeCode: string) {
	"use cache";
	cacheTag(sellerTag(storeCode));
	applyCacheTier("SELLER_PROFILE");
	return fillFetch(
		"store",
		async () => {
			const store = await fetchPublicStore(storeCode, {
				locale: defaultLocale,
				signal: upstreamSignal(),
			});
			if (store) cacheTag(sellerTag(store.storeId));
			return store;
		},
		{
			key: ["store", storeCode],
			endpoint: "SellerPublicService/GetStore",
		},
	);
}

export function getCachedStore(storeCode: string) {
	return getCachedStoreOrThrow(storeCode).catch(prerenderSafe(null));
}

export function getCachedStoreOrThrow(storeCode: string) {
	return readStore(storeCode).then(settled);
}

async function readSitemapStores() {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.sellers);
	applyCacheTier("SELLER_PROFILE");
	return fillFetch(
		"sitemap-stores",
		() =>
			fetchAllStoresForSitemap({
				locale: defaultLocale,
				pageSignal: upstreamSignal,
			}),
		{ key: ["sitemap-stores"], endpoint: "SellerPublicService/ListStores" },
	);
}

export function getCachedSitemapStores() {
	return readSitemapStores().then(settled);
}

async function readSellerReviewStats(id: string) {
	"use cache";
	cacheTag(sellerTag(id));
	applyCacheTier("SELLER_PROFILE");
	return fillFetch(
		"seller-review-stats",
		() =>
			absentAs(null, () =>
				fetchStoreReviewStats(id, {
					locale: defaultLocale,
					signal: upstreamSignal(),
				}),
			),
		{
			key: ["seller-review-stats", id],
			endpoint: "ReviewPublicService/GetStoreReviewStats",
		},
	);
}

async function absentAs<T, E>(
	absent: E,
	read: () => Promise<T>,
): Promise<T | E> {
	try {
		return await read();
	} catch (err) {
		if (ConnectError.from(err).code === Code.NotFound) return absent;
		throw err;
	}
}

export interface ProductReviewsResult {
	reviews: ReviewPage["reviews"];

	total: number;
	stats: ReviewStats;
}

async function readProductReviews(id: string, pageSize: number) {
	"use cache";
	cacheTag(productTag(id));
	applyCacheTier("REVIEWS");
	return fillFetch(
		"product-reviews",
		async (): Promise<ProductReviewsResult | null> => {
			const opts = { locale: defaultLocale, signal: upstreamSignal() } as const;
			return absentAs(null, async () => {
				const [page, stats] = await Promise.all([
					fetchProductReviewsPage(id, { pageSize, ...opts }),
					fetchProductReviewStats(id, opts),
				]);
				return { reviews: page.reviews, total: stats.totalCount, stats };
			});
		},
		{
			key: ["product-reviews", id, String(pageSize)],
			endpoint: "ReviewPublicService/ListProductReviews",
		},
	);
}

export function getCachedProductReviews(id: string, pageSize = 10) {
	return readProductReviews(id, pageSize).then(settled);
}

async function readSellerProducts(id: string, page: number, pageSize: number) {
	"use cache";
	cacheTag(sellerTag(id), PUBLIC_CACHE_TAGS.products);
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		"seller-products",
		() => fetchSellerProducts(id, page, pageSize, true),
		{
			key: ["seller-products", id, String(page), String(pageSize)],
			endpoint: "/public/sellers/{id}/products",
		},
	);
}

export function getCachedSellerProducts(id: string, page = 1, pageSize = 12) {
	return readSellerProducts(id, page, pageSize).then(settled);
}

async function readHotProducts(limit: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.products);
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		"hot-products",
		() => fetchHotProducts(limit, { strict: true }),
		{
			key: ["hot-products", String(limit)],
			endpoint: "/public/products?sort=SALES",
		},
	);
}

export function getCachedHotProducts(limit = 8) {
	return readHotProducts(limit).then(settled);
}

async function readProductsFirstPage(pageSize: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.products);
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		"products-first-page",
		() =>
			fetchProducts("", 1, pageSize, undefined, undefined, {
				strict: true,
			}),
		{
			key: ["products-first-page", String(pageSize)],
			endpoint: "/public/products",
		},
	);
}

export function getCachedProductsFirstPage(pageSize = 100) {
	return readProductsFirstPage(pageSize).then(settled);
}

async function readStrictProductsPage(page: number, pageSize: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.products);
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		`products-page-${page}`,
		() =>
			fetchProducts("", page, pageSize, undefined, undefined, {
				strict: true,
			}),
		{
			key: ["products-strict-page", String(page), String(pageSize)],
			endpoint: "/public/products",
		},
	);
}

export function getCachedStrictProductsPage(page = 1, pageSize = 24) {
	return readStrictProductsPage(page, pageSize).then(settled);
}

async function readRecommendedSellers(limit: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.sellers);
	applyCacheTier("DISCOVERY");
	return fillFetch(
		"recommended-sellers",
		() => fetchRecommendedStores(limit, { locale: defaultLocale }),
		{
			key: ["recommended-sellers", String(limit)],
			endpoint: "DiscoveryPublicService/SuggestRecommendedSellers",
		},
	);
}

export function getCachedRecommendedSellers(limit = 8) {
	return readRecommendedSellers(limit).then(settled);
}

async function readPublicPosts(pageSize: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.posts);
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		"public-posts",
		() =>
			fetchPostsPage({
				pageSize,
				strict: true,
				signal: upstreamSignal(),
				locale: defaultLocale,
			}),
		{
			key: ["public-posts", String(pageSize)],
			endpoint: "SocialPublicService/ListPosts",
		},
	);
}

export function getCachedPublicPosts(pageSize = 8) {
	return readPublicPosts(pageSize).then(settled);
}

async function readStorePosts(storeId: string, pageSize: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.posts, sellerTag(storeId));
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		"store-posts",
		() =>
			fetchPostsPage({
				storeId,
				pageSize,
				strict: true,
				signal: upstreamSignal(),
				locale: defaultLocale,
			}),
		{
			key: ["store-posts", storeId, String(pageSize)],
			endpoint: "SocialPublicService/ListPosts",
		},
	);
}

export function getCachedStorePosts(storeId: string, pageSize = 12) {
	return readStorePosts(storeId, pageSize).then(settled);
}

async function readTrendingPosts(count: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.posts);
	applyCacheTier("DISCOVERY");
	return fillFetch(
		"trending-posts",
		() =>
			fetchTrendingPosts(count, {
				signal: upstreamSignal(),
				strict: true,
				locale: defaultLocale,
			}),
		{
			key: ["trending-posts", String(count)],
			endpoint: "SocialPublicService/SuggestTrendingPosts",
		},
	);
}

export function getCachedTrendingPosts(count = 5) {
	return readTrendingPosts(count).then(settled);
}

async function readCategoryTree(locale: AppLocale) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.categories);
	applyCacheTier("TAXONOMY");
	return fillFetch(
		"category-tree",
		() => listCategories({ locale, signal: upstreamSignal() }),
		{
			key: ["category-tree", locale],
			endpoint: "CatalogPublicService/ListCategories",
		},
	);
}

export async function getCachedCategoryTree(locale: AppLocale = defaultLocale) {
	return settled(await readCategoryTree(locale));
}

async function readPopularHashtags(limit: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.hashtags);
	applyCacheTier("DISCOVERY");
	return fillFetch(
		"popular-hashtags",
		() => fetchPopularHashtags({ limit, strict: true }),
		{
			key: ["popular-hashtags", String(limit)],
			endpoint: "/public/hashtags/popular",
		},
	);
}

export function getCachedPopularHashtags(limit = 8) {
	return readPopularHashtags(limit).then(settled);
}

async function readTrendingPostTags(limit: number) {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.posts);
	applyCacheTier("DISCOVERY");
	return fillFetch(
		"trending-post-tags",
		() =>
			fetchTrendingPostTags({
				limit,
				signal: upstreamSignal(),
				locale: defaultLocale,
			}),
		{
			key: ["trending-post-tags", String(limit)],
			endpoint: "SocialPublicService/SuggestTrendingTags",
		},
	);
}

export function getCachedTrendingPostTags(limit = 8) {
	return readTrendingPostTags(limit).then(settled);
}

export async function getCachedSellerReviews(id: string) {
	return readSellerReviews(id).then(settled);
}

async function readSellerReviews(id: string) {
	"use cache";
	cacheTag(sellerTag(id));
	applyCacheTier("SELLER_PROFILE");
	return fillFetch(
		"seller-reviews",
		(): Promise<ReviewPage> =>
			absentAs({ reviews: [], nextPageToken: "" }, () =>
				fetchStoreReviewsPage(id, {
					locale: defaultLocale,
					signal: upstreamSignal(),
				}),
			),
		{
			key: ["seller-reviews", id],
			endpoint: "ReviewPublicService/ListStoreReviews",
		},
	);
}

type StorefrontProducts = {
	records: ProductRecord[];
	total: number;
	totalPages: number;
};

async function readSellerStorefrontProducts(
	id: string,
	page: number,
	pageSize: number,
): Promise<StorefrontProducts | BuildReadFailed> {
	"use cache";
	cacheTag(sellerTag(id), PUBLIC_CACHE_TAGS.products);
	applyCacheTier("COMMERCE_LIVE");
	const json = await fillFetch(
		"seller-storefront-products",
		() =>
			fetchProducts("", page, pageSize, undefined, undefined, {
				sellerStoreIds: [id],
				strict: true,
			}),
		{
			key: ["seller-storefront-products", id, String(page), String(pageSize)],
			endpoint: "/public/products",
		},
	);
	if (isBuildReadFailed(json)) return json;
	const data = (
		json as {
			data?: { records?: unknown[]; total?: number; totalPages?: number };
		} | null
	)?.data;
	const records = (data?.records ?? []) as ProductRecord[];
	const total = Number(data?.total ?? 0) || 0;
	const totalPages =
		Number(data?.totalPages ?? 0) || Math.ceil(total / pageSize) || 0;
	return { records, total, totalPages };
}

export async function getCachedSellerStorefrontProducts(
	id: string,
	page = 1,
	pageSize = 12,
): Promise<StorefrontProducts> {
	if (!/^\d+$/.test(id)) return { records: [], total: 0, totalPages: 0 };
	return settled(await readSellerStorefrontProducts(id, page, pageSize));
}
