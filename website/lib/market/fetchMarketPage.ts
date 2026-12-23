import {
	type ListTotal,
	type ProductCardPage,
	type ProductListFilter,
	searchProducts,
	toProductCard,
} from "@/lib/catalog/public";
import { buyerAppClient } from "@/lib/connect/buyer";
import type { PublicTransportOptions } from "@/lib/connect/transport";
import type { MarketFetchParams } from "./listFilters";
import { productCardToItem } from "./productItem";
import type { MarketProductItem } from "./types";

export interface MarketTokenPage {
	products: MarketProductItem[];
	nextPageToken: string;
	priceFilterCurrencyCode?: string;
	total?: ListTotal;
}

export function toListFilter(params: MarketFetchParams): ProductListFilter {
	return {
		...(params.categoryIds?.length ? { categoryIds: params.categoryIds } : {}),
		...(params.priceMin !== undefined ? { priceMin: params.priceMin } : {}),
		...(params.priceMax !== undefined ? { priceMax: params.priceMax } : {}),
		...(params.hashtags?.length ? { hashtags: params.hashtags } : {}),
		...(params.onSale ? { onSale: true } : {}),
	};
}

async function fetchCards(
	params: MarketFetchParams,
	pageSize: number,
	pageToken: string,
	signal: AbortSignal | undefined,
	transport: PublicTransportOptions,
): Promise<ProductCardPage & { total?: number; totalIsLowerBound?: boolean }> {
	if (params.followedStores) {
		const res = await buyerAppClient().listFollowedStoreProducts(
			{ pageSize, pageToken },
			{ signal },
		);
		return {
			items: res.products.map(toProductCard),
			nextPageToken: res.nextPageToken,
		};
	}
	return searchProducts(
		{
			query: params.keyword.trim(),
			filter: toListFilter(params),
			...(params.sort !== undefined ? { sort: params.sort } : {}),
			pageSize,
			pageToken,
		},
		{ ...transport, signal },
	);
}

export async function fetchMarketTokenPage({
	fetchParams,
	pageSize,
	pageToken = "",
	signal,
	transport = {},
}: {
	fetchParams: MarketFetchParams;
	pageSize: number;
	pageToken?: string;
	signal?: AbortSignal;
	transport?: PublicTransportOptions;
}): Promise<MarketTokenPage> {
	const page = await fetchCards(
		fetchParams,
		pageSize,
		pageToken,
		signal,
		transport,
	);
	return {
		products: page.items.map(productCardToItem),
		nextPageToken: page.nextPageToken,
		priceFilterCurrencyCode: page.priceFilterCurrencyCode,
		...(page.total !== undefined
			? {
					total: {
						size: page.total,
						isLowerBound: page.totalIsLowerBound ?? false,
					},
				}
			: {}),
	};
}
