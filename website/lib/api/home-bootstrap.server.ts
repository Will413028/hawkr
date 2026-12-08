import "server-only";

import {
	getCachedCategoryTree,
	getCachedHotProducts,
	getCachedProductsFirstPage,
	getCachedPublicPosts,
	getCachedRecommendedSellers,
} from "@/lib/api/cached";
import type { HomeTabBootstrapV1 } from "@/lib/api/tab-bootstrap";
import { defaultLocale } from "@/lib/intl/locales";
import { categoryGroupsFromTree } from "@/lib/market/categoryGroups";

export const EMPTY_HOME_BOOTSTRAP: HomeTabBootstrapV1 = {
	schemaVersion: "home.v3",
	hotProducts: [],
	products: { data: { records: [] } },
	recommendedSellers: [],
	posts: { pageSize: 8, nextPageToken: "", records: [] },
	categoryGroups: [],
};

export async function loadHomeRenderBootstrap(): Promise<HomeTabBootstrapV1> {
	const [hotProducts, products, recommendedSellers, posts, categoryTree] =
		await Promise.all([
			getCachedHotProducts(8, defaultLocale),
			getCachedProductsFirstPage(100),
			getCachedRecommendedSellers(24),
			getCachedPublicPosts(8),
			getCachedCategoryTree(defaultLocale),
		]);
	return {
		schemaVersion: "home.v3",
		hotProducts,
		products,
		recommendedSellers,
		posts,
		categoryGroups: categoryGroupsFromTree(categoryTree),
	};
}
