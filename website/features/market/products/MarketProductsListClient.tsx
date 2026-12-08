"use client";

import * as React from "react";
import type { StoryItem } from "@/features/feed/components/StoryRail";
import type { MarketProductItem } from "@/features/market/components/MarketProductsList";
import { useUrlSearchParams } from "@/lib/hooks/useUrlSearchParams";
import {
	deriveMarketListView,
	type MarketListParams,
} from "@/lib/market/deriveListView";
import type { CategoryNode } from "@/lib/market/listFilters";
import MarketProductsListLayout from "./MarketProductsListLayout";

interface MarketProductsListClientProps {
	categoryList: CategoryNode[];
	sellerStories: StoryItem[];
	trendingHashtags: Array<{ name: string; label?: string }>;
	pageSize: number;

	defaultProducts: MarketProductItem[];
	defaultInitialDone: boolean;
	defaultNextPageToken: string;
}

export default function MarketProductsListClient({
	categoryList,
	sellerStories,
	trendingHashtags,
	pageSize,
	defaultProducts,
	defaultInitialDone,
	defaultNextPageToken,
}: MarketProductsListClientProps) {
	const search = useUrlSearchParams();
	const params: MarketListParams = React.useMemo(
		() => ({
			q: search.get("q") ?? undefined,
			category: search.get("category") ?? undefined,
			categories: search.get("categories") ?? undefined,
			priceMin: search.get("priceMin") ?? undefined,
			priceMax: search.get("priceMax") ?? undefined,
			hashtags: search.get("hashtags") ?? undefined,
			sort: search.get("sort") ?? undefined,
			tab: search.get("tab") ?? undefined,
		}),
		[search],
	);
	const view = React.useMemo(
		() =>
			deriveMarketListView(params, {
				categoryList,
				trendingHashtags,
			}),
		[params, categoryList, trendingHashtags],
	);

	const isCanonical =
		!view.hasActiveFilters &&
		!view.isFollowTab &&
		view.currentSort === "推薦" &&
		view.currentTab === "recommend";
	let products = defaultProducts;
	let initialDone = defaultInitialDone;
	let initialNextPageToken = defaultNextPageToken;
	let seedInitialData = true;
	if (view.isFollowTab) {
		products = [];
		initialDone = false;
		initialNextPageToken = "";
	} else if (!isCanonical) {
		products = [];
		initialDone = false;
		initialNextPageToken = "";
		seedInitialData = false;
	}

	return (
		<MarketProductsListLayout
			categories={categoryList}
			sellerStories={sellerStories}
			currentCategories={view.currentCategories}
			currentPriceMin={view.currentPriceMin}
			currentPriceMax={view.currentPriceMax}
			currentHashtags={view.currentHashtags}
			currentSort={view.currentSort}
			currentQuery={view.currentQuery}
			currentTab={view.currentTab}
			fetchParams={view.fetchParams}
			pageSize={pageSize}
			appliedChips={view.appliedChips}
			clearAllHref={view.clearAllHref}
			sortLinks={view.sortLinks}
			hashtagLinks={view.hashtagLinks}
			products={products}
			initialDone={initialDone}
			initialNextPageToken={initialNextPageToken}
			seedInitialData={seedInitialData}
			hasActiveFilters={view.hasActiveFilters}
		/>
	);
}
