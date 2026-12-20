import {
	listProducts,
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
}

function toListFilter(params: MarketFetchParams): ProductListFilter {
	return {
		...(params.categoryIds?.length ? { categoryIds: params.categoryIds } : {}),
		...(params.priceMin !== undefined ? { priceMin: params.priceMin } : {}),
		...(params.priceMax !== undefined ? { priceMax: params.priceMax } : {}),
		...(params.hashtags?.length ? { hashtags: params.hashtags } : {}),
	};
}

async function fetchCards(
	params: MarketFetchParams,
	pageSize: number,
	pageToken: string,
	signal: AbortSignal | undefined,
	transport: PublicTransportOptions,
): Promise<ProductCardPage> {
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
	const query = params.keyword.trim();
	const common = {
		filter: toListFilter(params),
		...(params.sort !== undefined ? { sort: params.sort } : {}),
		pageSize,
		pageToken,
	};
	return query
		? searchProducts({ query, ...common }, { ...transport, signal })
		: listProducts(common, { ...transport, signal });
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
	};
}
