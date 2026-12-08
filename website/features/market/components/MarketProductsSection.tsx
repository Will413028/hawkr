import type { MarketProductItem } from "@/features/market/components/MarketProductsList";
import { fetchProducts } from "@/lib/api";
import { getCachedProductsFirstPage } from "@/lib/api/cached";
import {
	type MarketFetchParams,
	mapProduct,
	type ProductRecord,
} from "@/lib/market/listFilters";

interface MarketProductsSectionLoadOptions {
	fetchParams: MarketFetchParams;
	pageSize: number;
	isFollowTab: boolean;
}

export async function loadMarketProductsSection({
	fetchParams,
	pageSize,
	isFollowTab,
}: MarketProductsSectionLoadOptions): Promise<{
	products: MarketProductItem[];
	initialDone: boolean;
}> {
	let products: MarketProductItem[] = [];
	let initialDone = false;

	if (!isFollowTab) {
		const isCanonicalNavbarLanding =
			!fetchParams.keyword &&
			!fetchParams.categoryId &&
			!fetchParams.sort &&
			!fetchParams.hashtags?.length &&
			fetchParams.priceMin == null &&
			fetchParams.priceMax == null;

		const productJson = await (isCanonicalNavbarLanding
			? getCachedProductsFirstPage(100)
			: fetchProducts(
					fetchParams.keyword,
					1,
					pageSize,
					fetchParams.categoryId,
					fetchParams.sort,
					{
						hashtags: fetchParams.hashtags,
						priceMin: fetchParams.priceMin,
						priceMax: fetchParams.priceMax,
					},
				)
		).catch(() => ({ data: { records: [] as unknown[] } }));
		const fetchedRecords = (productJson?.data?.records ||
			[]) as ProductRecord[];
		const rawRecords = isCanonicalNavbarLanding
			? fetchedRecords.slice(0, pageSize)
			: fetchedRecords;
		products = rawRecords.map(mapProduct);
		initialDone = fetchedRecords.length < pageSize;
	}
	return { products, initialDone };
}
