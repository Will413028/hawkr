import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { HomeBlockKind } from "@hawkr/api/gen/hawkr/discovery/v1alpha1/discovery_pb";
import { describe, expect, it, vi } from "vitest";
import * as homeBlocks from "@/lib/discovery/home-blocks";
import {
	buildHomeBlocks,
	homeCollectionPageFingerprint,
	homeItemListProductIds,
	loadNextCollectionPage,
	toHomeProductItem,
} from "@/lib/discovery/home-blocks";
import { queryKeys } from "@/lib/query/keys";

describe("home blocks", () => {
	it("keeps the RPC response order even when positions differ", () => {
		const blocks = buildHomeBlocks([
			{
				position: 9,
				kind: HomeBlockKind.POSTS,
				title: "Posts",
				intro: "Latest posts",
				products: [],
				nextPageToken: "",
			},
			{
				position: 1,
				kind: HomeBlockKind.COLLECTION,
				collectionId: "collection-1",
				title: "Collection",
				intro: "Selected products",
				products: [],
				nextPageToken: "next-1",
			},
		]);

		expect(blocks.map((block) => block.kind)).toEqual(["POSTS", "COLLECTION"]);
	});

	it("deduplicates JSON-LD product IDs in first-occurrence order", () => {
		const blocks = buildHomeBlocks([
			{
				position: 2,
				kind: HomeBlockKind.COLLECTION,
				collectionId: "collection-1",
				title: "First",
				intro: "",
				products: [{ id: "product-1" } as never, { id: "product-2" } as never],
				nextPageToken: "",
			},
			{
				position: 1,
				kind: HomeBlockKind.COLLECTION,
				collectionId: "collection-2",
				title: "Second",
				intro: "",
				products: [{ id: "product-1" } as never],
				nextPageToken: "",
			},
		]);

		expect(homeItemListProductIds(blocks)).toEqual(["product-1", "product-2"]);
	});

	it("does not expose a cart SKU for unknown product availability", () => {
		const item = toHomeProductItem({
			id: "product-1",
			categoryId: "category-1",
			title: "Product",
			coverUrl: "",
			minPrice: 100,
			maxPrice: 100,
			availability: ProductAvailability.UNSPECIFIED,
			salesCount: 0,
			favoriteCount: 0,
			reviewCount: 0,
			singleSkuId: "sku-1",
		});

		expect(item).not.toHaveProperty("singleSkuId");
	});

	it("loads a collection continuation with its collection ID and returned token", async () => {
		const listCollectionProducts = vi.fn().mockResolvedValue({
			items: [],
			nextPageToken: "next-2",
		});

		await loadNextCollectionPage(
			{ collectionId: "collection-1", nextPageToken: "next-1" },
			"en",
			listCollectionProducts,
		);

		expect(listCollectionProducts).toHaveBeenCalledWith(
			{ collectionId: "collection-1", pageToken: "next-1", pageSize: 20 },
			{ locale: "en" },
		);
	});

	it("keeps partial and failed cache reads out of returned cache values", async () => {
		const { readFile } = await import("node:fs/promises");
		const { fileURLToPath } = await import("node:url");
		const [bootstrap, page, homePage] = await Promise.all([
			readFile(
				fileURLToPath(
					new URL("../../lib/api/home-bootstrap.server.ts", import.meta.url),
				),
				"utf8",
			),
			readFile(
				fileURLToPath(
					new URL("../../app/[locale]/(public)/page.tsx", import.meta.url),
				),
				"utf8",
			),
			readFile(
				fileURLToPath(new URL("./HomePage.tsx", import.meta.url)),
				"utf8",
			),
		]);

		expect(bootstrap).toMatch(
			/if \(response\.partial\)\s*\{\s*throw new Error/,
		);
		expect(bootstrap).toMatch(
			/await connection\(\)[\s\S]*?readCachedHomeBlocks\(/,
		);
		expect(bootstrap).toMatch(/catch\s*\{[\s\S]*?readFreshHomeBlocks\(/);
		expect(page).not.toMatch(/EMPTY_HOME_BOOTSTRAP|prerenderSafe/);
		expect(homePage).not.toMatch(/useQuery|initialData/);
		const homeBlocksSource = await readFile(
			fileURLToPath(new URL("./components/HomeBlocks.tsx", import.meta.url)),
			"utf8",
		);
		const collectionSource = await readFile(
			fileURLToPath(
				new URL("./components/HomeCollectionSection.tsx", import.meta.url),
			),
			"utf8",
		);
		expect(homeBlocksSource).toMatch(/seedFirstPage=\{!response\.partial\}/);
		expect(collectionSource).toMatch(/seedFirstPage\s*\?\s*\{\s*initialData:/);
		expect(collectionSource).toMatch(
			/initialPageParam: seedFirstPage \? "" : block\.nextPageToken/,
		);
	});

	it("enters dynamic rendering before each cached home section read", async () => {
		const { readFile } = await import("node:fs/promises");
		const { fileURLToPath } = await import("node:url");
		const sections = [
			["./components/HomeCategorySection.tsx", "getCachedCategoryTree"],
			["./components/HomeSellersSection.tsx", "getCachedRecommendedSellers"],
			["./components/HomePostsSection.tsx", "getCachedPublicPosts"],
		] as const;

		for (const [path, reader] of sections) {
			const source = await readFile(
				fileURLToPath(new URL(path, import.meta.url)),
				"utf8",
			);
			expect(source).toMatch(
				new RegExp(`await connection\\(\\)[\\s\\S]*?${reader}\\(`),
			);
		}
	});

	it("uses a bounded timeout for each home upstream", async () => {
		const { readFile } = await import("node:fs/promises");
		const { fileURLToPath } = await import("node:url");
		const [bootstrap, cached, config, categories, sellers, posts] =
			await Promise.all(
				[
					"../../lib/api/home-bootstrap.server.ts",
					"../../lib/api/cached.ts",
					"../../lib/config/env.ts",
					"./components/HomeCategorySection.tsx",
					"./components/HomeSellersSection.tsx",
					"./components/HomePostsSection.tsx",
				].map((path) =>
					readFile(fileURLToPath(new URL(path, import.meta.url)), "utf8"),
				),
			);

		expect(bootstrap).toMatch(/HOME_SECTION_TIMEOUT_MS\s*=\s*4_000/);
		expect(bootstrap).toMatch(
			/AbortSignal\.timeout\([\s\S]*?Math\.min\(HOME_SECTION_TIMEOUT_MS, getEnv\(\)\.apiTimeoutMs\)/,
		);
		expect(cached).toMatch(
			/AbortSignal\.timeout\(Math\.min\(timeoutMs \?\? callerBudget, callerBudget\)\)/,
		);
		expect(cached.match(/signal: upstreamSignal\(timeoutMs\)/g)).toHaveLength(
			3,
		);
		expect(categories).toMatch(
			/getCachedCategoryTree\(locale, HOME_SECTION_TIMEOUT_MS\)/,
		);
		expect(sellers).toMatch(
			/getCachedRecommendedSellers\(24, locale, HOME_SECTION_TIMEOUT_MS\)/,
		);
		expect(posts).toMatch(
			/getCachedPublicPosts\(8, locale, HOME_SECTION_TIMEOUT_MS\)/,
		);
		expect(config).toMatch(/dev:\s*30_000/);
		expect(config).toMatch(/prod:\s*15_000/);
	});

	it("keeps seller and post reads in independent section components", async () => {
		const { readFile } = await import("node:fs/promises");
		const { fileURLToPath } = await import("node:url");
		const [blocks, sellers, posts] = await Promise.all([
			readFile(
				fileURLToPath(new URL("./components/HomeBlocks.tsx", import.meta.url)),
				"utf8",
			),
			readFile(
				fileURLToPath(
					new URL("./components/HomeSellersSection.tsx", import.meta.url),
				),
				"utf8",
			),
			readFile(
				fileURLToPath(
					new URL("./components/HomePostsSection.tsx", import.meta.url),
				),
				"utf8",
			),
		]);

		expect(blocks).toMatch(/blocks\.map\(/);
		expect(blocks).toMatch(/<HomeSellersSection/);
		expect(blocks).toMatch(/<HomePostsSection/);
		expect(blocks).toMatch(
			/<HomeSectionErrorBoundary key=\{key\}>[\s\S]*?<Suspense/,
		);
		expect(sellers).toMatch(/loadHomeSectionOrHide\(/);
		expect(posts).toMatch(/loadHomeSectionOrHide\(/);
	});

	it("passes the query abort signal and starts a new request after abort", async () => {
		const firstRequest = new AbortController();
		const retryRequest = new AbortController();
		const receivedSignals: Array<AbortSignal | undefined> = [];
		const listCollectionProducts = vi
			.fn()
			.mockImplementationOnce((_params, options) => {
				receivedSignals.push(options.signal);
				return Promise.reject(new DOMException("aborted", "AbortError"));
			})
			.mockImplementationOnce((_params, options) => {
				receivedSignals.push(options.signal);
				return Promise.resolve({ items: [], nextPageToken: "next-2" });
			});

		await expect(
			loadNextCollectionPage(
				{ collectionId: "collection-1", nextPageToken: "next-1" },
				"en",
				listCollectionProducts,
				firstRequest.signal,
			),
		).rejects.toThrow("aborted");
		await loadNextCollectionPage(
			{ collectionId: "collection-1", nextPageToken: "next-1" },
			"en",
			listCollectionProducts,
			retryRequest.signal,
		);

		expect(listCollectionProducts).toHaveBeenCalledTimes(2);
		expect(receivedSignals).toEqual([firstRequest.signal, retryRequest.signal]);
	});

	it("forwards the useInfiniteQuery abort signal to ListCollectionProducts", async () => {
		const { readFile } = await import("node:fs/promises");
		const { fileURLToPath } = await import("node:url");
		const component = await readFile(
			fileURLToPath(
				new URL("./components/HomeCollectionSection.tsx", import.meta.url),
			),
			"utf8",
		);

		expect(component).toMatch(/queryFn:\s*\(\{ pageParam, signal \}\)/);
		expect(component).toMatch(/listCollectionProducts,\s*signal/);
	});

	it("hides only a failed home section while sibling data still resolves", async () => {
		const loadHomeSectionOrHide = (
			homeBlocks as typeof homeBlocks & {
				loadHomeSectionOrHide?: <T>(
					read: () => Promise<T>,
				) => Promise<T | null>;
			}
		).loadHomeSectionOrHide;
		expect(loadHomeSectionOrHide).toBeTypeOf("function");
		if (!loadHomeSectionOrHide) return;

		const posts = [{ id: "post-1" }];
		const collections = [{ id: "product-1" }];
		const [sellersResult, postsResult, collectionsResult] = await Promise.all([
			loadHomeSectionOrHide(() => Promise.reject(new Error("seller read"))),
			loadHomeSectionOrHide(() => Promise.resolve(posts)),
			loadHomeSectionOrHide(() => Promise.resolve(collections)),
		]);

		expect(sellersResult).toBeNull();
		expect(postsResult).toBe(posts);
		expect(collectionsResult).toBe(collections);
	});

	it("deduplicates collection products across pages by product ID", () => {
		const homeCollectionProducts = (
			homeBlocks as typeof homeBlocks & {
				homeCollectionProducts?: (
					pages: Array<{ products: Array<{ id: string }> }>,
				) => Array<{ id: string }>;
			}
		).homeCollectionProducts;
		expect(homeCollectionProducts).toBeTypeOf("function");
		if (!homeCollectionProducts) return;

		expect(
			homeCollectionProducts([
				{ products: [{ id: "product-1" }, { id: "product-2" }] },
				{ products: [{ id: "product-2" }, { id: "product-3" }] },
			]),
		).toEqual([{ id: "product-1" }, { id: "product-2" }, { id: "product-3" }]);
	});

	it("resets the collection query only when the collection or first page changes", () => {
		const firstPage = {
			products: [{ id: "product-1" } as never],
			nextPageToken: "next-1",
		};
		const samePage = {
			products: [{ id: "product-1" } as never],
			nextPageToken: "next-1",
		};
		const updatedPage = {
			products: [{ id: "product-1", title: "Updated" } as never],
			nextPageToken: "next-2",
		};
		const sameKey = homeCollectionPageFingerprint(samePage);
		const updatedKey = homeCollectionPageFingerprint(updatedPage);

		expect(sameKey).toBe(homeCollectionPageFingerprint(firstPage));
		expect(updatedKey).not.toBe(sameKey);
		expect(
			queryKeys.home.collection("en", "collection-1", updatedKey),
		).not.toEqual(queryKeys.home.collection("en", "collection-2", updatedKey));
		return import("node:fs/promises").then(async ({ readFile }) => {
			const { fileURLToPath } = await import("node:url");
			const component = await readFile(
				fileURLToPath(
					new URL("./components/HomeCollectionSection.tsx", import.meta.url),
				),
				"utf8",
			);
			expect(component).toMatch(
				/queryKeys\.home\.collection\(\s*locale,\s*block\.collectionId,\s*firstPageFingerprint,\s*\)/,
			);
			expect(component).toMatch(/loadMoreFor === queryScope/);
		});
	});

	it("keeps load-more failures retryable with the existing market error text", async () => {
		const { readFile } = await import("node:fs/promises");
		const { fileURLToPath } = await import("node:url");
		const component = await readFile(
			fileURLToPath(
				new URL("./components/HomeCompactNewArrivals.tsx", import.meta.url),
			),
			"utf8",
		);
		expect(component).toMatch(/loadMoreError/);
		expect(component).toMatch(/useTranslations\("market\.follow"\)/);
		expect(component).toMatch(/onRetryLoadMore/);
	});
});
