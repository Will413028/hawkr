import "server-only";

import { cacheTag } from "next/cache";
import { connection } from "next/server";
import { fetchProducts } from "@/lib/api";
import {
	applyCacheTier,
	fillFetch,
	getCachedCategoryTree,
	getCachedHotProducts,
	getCachedProductsFirstPage,
	getCachedPublicPosts,
	getCachedRecommendedSellers,
	settled,
	upstreamSignal,
} from "@/lib/api/cached";
import type { HomeTabBootstrapV1 } from "@/lib/api/tab-bootstrap";
import {
	listCategories,
	listProducts,
	type ProductCard,
	ProductSort,
} from "@/lib/catalog/public";
import { homeBootstrapBudget } from "@/lib/config/env";
import {
	fetchRecommendedStores,
	type RecommendedStore,
} from "@/lib/discovery/recommended";
import { defaultLocale } from "@/lib/intl/locales";
import {
	type CategoryGroup,
	categoryGroupsFromTree,
} from "@/lib/market/categoryGroups";
import { fetchPostsPage, type PostsPage } from "@/lib/posts/repo";
import { PUBLIC_CACHE_TAGS } from "@/lib/seo/tags";

const EMPTY_POSTS: PostsPage = {
	pageSize: 8,
	nextPageToken: "",
	records: [],
};

type HomeLiveBootstrap = Pick<HomeTabBootstrapV1, "hotProducts" | "products">;
type HomeDiscoveryBootstrap = Pick<
	HomeTabBootstrapV1,
	"recommendedSellers" | "posts" | "categoryGroups"
>;

type LiveDomain = "hotProducts" | "products";

type DiscoveryDomain = "recommendedSellers" | "posts" | "categoryGroups";
type BootstrapDomain = LiveDomain | DiscoveryDomain;

const LIVE_DOMAINS: readonly BootstrapDomain[] = ["hotProducts", "products"];

interface Degradable<T> {
	value: T;
	degraded: BootstrapDomain[];
}

class BootstrapBudgetExceededError extends Error {
	constructor(label: string, budgetMs: number) {
		super(`${label} exceeded its ${budgetMs}ms bootstrap budget`);
		this.name = "BootstrapBudgetExceededError";
	}
}

function withDeadline<T>(
	work: Promise<T>,
	budgetMs: number,
	label: string,
): Promise<T> {
	let timer: ReturnType<typeof setTimeout> | undefined;
	const deadline = new Promise<never>((_resolve, reject) => {
		timer = setTimeout(
			() => reject(new BootstrapBudgetExceededError(label, budgetMs)),
			budgetMs,
		);
	});
	return Promise.race([work, deadline]).finally(() => {
		if (timer !== undefined) clearTimeout(timer);
	});
}

function remainingBudgetMs(deadlineAt: number, floorMs: number): number {
	return Math.max(deadlineAt - Date.now(), floorMs);
}

function orDegraded<T>(
	result: PromiseSettledResult<T>,
	domain: BootstrapDomain,
	degraded: BootstrapDomain[],
	empty: T,
): T {
	if (result.status === "fulfilled") return result.value;
	degraded.push(domain);
	return empty;
}

async function readHomeLiveBootstrap() {
	"use cache";
	cacheTag(PUBLIC_CACHE_TAGS.products);
	applyCacheTier("COMMERCE_LIVE");
	return fillFetch(
		"home-live-bootstrap",
		async () => {
			const [hotProducts, products] = await Promise.all([
				listProducts(
					{ sort: ProductSort.SALES, pageSize: 8 },
					{ locale: defaultLocale, signal: upstreamSignal() },
				).then((page) => page.items),
				fetchProducts("", 1, 100, undefined, undefined, { strict: true }),
			]);
			return { hotProducts, products };
		},
		{
			key: ["home-live-bootstrap"],
			endpoint: "CatalogPublicService/ListProducts, /public/products",
		},
	);
}

async function readHomeDiscoveryBootstrap() {
	"use cache";
	cacheTag(
		PUBLIC_CACHE_TAGS.sellers,
		PUBLIC_CACHE_TAGS.posts,
		PUBLIC_CACHE_TAGS.categories,
	);
	applyCacheTier("DISCOVERY");
	return fillFetch(
		"home-discovery-bootstrap",
		async () => {
			const [recommendedSellers, posts, categoryTree] = await Promise.all([
				fetchRecommendedStores(24, { locale: defaultLocale }),
				fetchPostsPage({ pageSize: 8, strict: true }),
				listCategories({ locale: defaultLocale }),
			]);
			return {
				recommendedSellers,
				posts,
				categoryGroups: categoryGroupsFromTree(categoryTree),
			};
		},
		{
			key: ["home-discovery-bootstrap"],
			endpoint:
				"DiscoveryPublicService/SuggestRecommendedSellers, /public/posts, /public/categories/tree",
		},
	);
}

async function getCachedHomeLiveBootstrap(): Promise<HomeLiveBootstrap> {
	return settled(await readHomeLiveBootstrap());
}

async function getCachedHomeDiscoveryBootstrap(): Promise<HomeDiscoveryBootstrap> {
	return settled(await readHomeDiscoveryBootstrap());
}

async function fallbackLiveBootstrap(
	budgetMs: number,
): Promise<Degradable<HomeLiveBootstrap>> {
	const [hotProducts, products] = await Promise.allSettled([
		withDeadline(
			getCachedHotProducts(8, defaultLocale),
			budgetMs,
			"hotProducts",
		),
		withDeadline(getCachedProductsFirstPage(100), budgetMs, "products"),
	]);
	const degraded: BootstrapDomain[] = [];
	return {
		value: {
			hotProducts: orDegraded(
				hotProducts,
				"hotProducts",
				degraded,
				[] as ProductCard[],
			),
			products: orDegraded<unknown>(products, "products", degraded, {
				data: { records: [] },
			}),
		},
		degraded,
	};
}

async function fallbackDiscoveryBootstrap(
	budgetMs: number,
): Promise<Degradable<HomeDiscoveryBootstrap>> {
	const [recommendedSellers, posts, categoryGroups] = await Promise.allSettled([
		withDeadline(getCachedRecommendedSellers(24), budgetMs, "sellers"),
		withDeadline(getCachedPublicPosts(8), budgetMs, "posts"),
		withDeadline(
			getCachedCategoryTree(defaultLocale).then(categoryGroupsFromTree),
			budgetMs,
			"categories",
		),
	]);
	const degraded: BootstrapDomain[] = [];
	return {
		value: {
			recommendedSellers: orDegraded(
				recommendedSellers,
				"recommendedSellers",
				degraded,
				[] as RecommendedStore[],
			),
			posts: orDegraded(posts, "posts", degraded, EMPTY_POSTS),
			categoryGroups: orDegraded(
				categoryGroups,
				"categoryGroups",
				degraded,
				[] as CategoryGroup[],
			),
		},
		degraded,
	};
}

export async function GET() {
	await connection();
	const budget = homeBootstrapBudget();
	const deadlineAt = Date.now() + budget.totalMs;
	const intact = <T>(value: T): Degradable<T> => ({ value, degraded: [] });
	const [live, discovery] = await Promise.all([
		withDeadline(getCachedHomeLiveBootstrap(), budget.totalMs, "live")
			.then(intact)
			.catch(() =>
				fallbackLiveBootstrap(
					remainingBudgetMs(deadlineAt, budget.fallbackFloorMs),
				),
			),
		withDeadline(getCachedHomeDiscoveryBootstrap(), budget.totalMs, "discovery")
			.then(intact)
			.catch(() =>
				fallbackDiscoveryBootstrap(
					remainingBudgetMs(deadlineAt, budget.fallbackFloorMs),
				),
			),
	]);

	const degraded = [...live.degraded, ...discovery.degraded];
	const unavailable = degraded.filter((domain) =>
		LIVE_DOMAINS.includes(domain),
	);
	if (unavailable.length > 0) {
		return Response.json(
			{ error: "bootstrap_unavailable", unavailable },
			{
				status: 503,
				headers: {
					"cache-control": "private, no-store",
					"x-content-type-options": "nosniff",
					"retry-after": "1",
				},
			},
		);
	}

	const payload: HomeTabBootstrapV1 & { degraded?: BootstrapDomain[] } = {
		schemaVersion: "home.v3",
		...live.value,
		...discovery.value,
		...(degraded.length > 0 ? { degraded } : {}),
	};

	return Response.json(payload, {
		headers: {
			"cache-control": "private, no-store",
			"x-content-type-options": "nosniff",
			...(degraded.length > 0
				? { "x-bootstrap-degraded": degraded.join(",") }
				: {}),
		},
	});
}
