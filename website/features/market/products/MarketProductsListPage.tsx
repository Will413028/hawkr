import { Suspense } from "react";
import JsonLd from "@/components/seo/JsonLd";
import { recommendedStoriesFromStores } from "@/features/feed/recommendedStories";
import {
	loadMarketLandingSection,
	MARKET_INITIAL_PAGE_SIZE,
} from "@/features/market/components/MarketProductsSection";
import {
	getCachedCategoryTree,
	getCachedPopularHashtags,
	getCachedRecommendedSellers,
} from "@/lib/api/cached";
import { type AppLocale, defaultLocale } from "@/lib/intl/locales";
import type { CategoryNode } from "@/lib/market/listFilters";
import { itemListSchema } from "@/lib/seo/jsonld";
import { productUrl } from "@/lib/seo/urls";
import MarketProductsListClient from "./MarketProductsListClient";

export default async function MarketProductsListPage({
	locale = defaultLocale,
}: {
	locale?: AppLocale;
} = {}) {
	const [categories, trendingHashtags, recommendedSellers] = await Promise.all([
		getCachedCategoryTree(locale).catch(() => [] as CategoryNode[]),
		getCachedPopularHashtags(8, locale).catch(() => []),
		getCachedRecommendedSellers(12).catch(() => []),
	]);
	const sellerStories = recommendedStoriesFromStores(recommendedSellers);
	const categoryList = Array.isArray(categories)
		? (categories as CategoryNode[])
		: [];
	const trendingHashtagList = trendingHashtags.map((tag) => ({
		name: tag.name,
		label: `#${tag.display || tag.name}`,
	}));

	const {
		products: initialProducts,
		initialDone,
		nextPageToken,
		total,
	} = await loadMarketLandingSection({
		pageSize: MARKET_INITIAL_PAGE_SIZE,
		locale,
	});
	const productUrls = initialProducts.map((product) =>
		productUrl(product.id, locale),
	);

	return (
		<div className="market-page market-public-page w-[min(1440px,calc(100%_-_48px))] mx-auto pt-[var(--page-start-gap,_6px)] pb-[60px]! max-[768px]:w-[min(100%_-_28px,680px)]">
			{productUrls.length > 0 && <JsonLd data={itemListSchema(productUrls)} />}
			<Suspense fallback={null}>
				<MarketProductsListClient
					categoryList={categoryList}
					sellerStories={sellerStories}
					trendingHashtags={trendingHashtagList}
					pageSize={MARKET_INITIAL_PAGE_SIZE}
					defaultProducts={initialProducts}
					defaultInitialDone={initialDone}
					defaultNextPageToken={nextPageToken}
					defaultTotal={total}
				/>
			</Suspense>
		</div>
	);
}
