"use client";

import { keepPreviousData, skipToken, useQuery } from "@tanstack/react-query";
import {
	getProductFilterOptions,
	type ProductFilterOptions,
} from "@/lib/catalog/public";
import { toListFilter } from "@/lib/market/fetchMarketPage";
import type { MarketFetchParams } from "@/lib/market/listFilters";
import { queryKeys } from "@/lib/query/keys";

export function useProductFilterOptions(
	fetchParams: MarketFetchParams | undefined,
): ProductFilterOptions | undefined {
	const conditions =
		fetchParams && !fetchParams.followedStores
			? {
					query: fetchParams.keyword.trim(),
					filter: toListFilter(fetchParams),
				}
			: null;
	const query = useQuery({
		queryKey: queryKeys.products.filterOptions(conditions ?? undefined),
		queryFn: conditions
			? ({ signal }) => getProductFilterOptions(conditions, { signal })
			: skipToken,
		placeholderData: keepPreviousData,
	});
	return conditions && !query.isError ? query.data : undefined;
}
