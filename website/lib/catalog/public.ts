import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	HashtagMatch,
	type Product,
	ProductAvailability,
	type ProductFilterSchema,
	ProductSort,
	type ProductSummary,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { StoreCardStatus } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import type { MoneyValue } from "@hawkr/api/proto/money";
import { catalogPublicClient } from "@/lib/connect/catalog";
import type { PublicTransportOptions } from "@/lib/connect/transport";
import { imageUri } from "@/lib/media/image";
import { minorNumber } from "@/lib/money/minor-units";

export type { Product };
export { ProductAvailability, ProductSort };

export interface CatalogReadOptions extends PublicTransportOptions {
	signal?: AbortSignal;
}

export interface CatalogCategory {
	id: string;
	name: string;
	children: CatalogCategory[];
}

export interface ProductCard {
	id: string;
	categoryId: string;
	title: string;
	coverUrl: string;
	minPrice: number;
	maxPrice: number;
	availability: ProductAvailability;
	salesCount: number;
	favoriteCount: number;
	ratingAverage?: number;
	reviewCount: number;
	compareAtMinPrice?: number;
	compareAtMaxPrice?: number;
	singleSkuId?: string;
	store?: {
		id: string;
		storeCode: string;
		name: string;
		regionCode: string;
		locality: string;
		logoUrl: string;
	};
}

export interface ProductListFilter {
	categoryIds?: string[];
	priceMin?: number;
	priceMax?: number;
	hashtags?: string[];
	matchAllHashtags?: boolean;
	storeIds?: string[];
	onSale?: boolean;
}

export interface ListTotal {
	size: number;
	isLowerBound: boolean;
}

export interface ProductFilterOptions {
	categoryCounts: Record<string, number>;
	onSaleCount: number;
	minPrice?: MoneyValue;
	maxPrice?: MoneyValue;
	total: ListTotal;
}

export interface ProductCardPage {
	items: ProductCard[];
	nextPageToken: string;
	priceFilterCurrencyCode?: string;
}

export interface ProductSearchPage extends ProductCardPage {
	total: number;
	totalIsLowerBound: boolean;
}

export interface HashtagStat {
	name: string;
	display: string;
	productCount: number;
}

function split(opts: CatalogReadOptions) {
	const { signal, ...transport } = opts;
	return { client: catalogPublicClient(transport), call: { signal } };
}

function toFilter(
	f: ProductListFilter = {},
): MessageInitShape<typeof ProductFilterSchema> {
	return {
		categoryIds: f.categoryIds ?? [],
		...(f.priceMin !== undefined ? { priceMin: BigInt(f.priceMin) } : {}),
		...(f.priceMax !== undefined ? { priceMax: BigInt(f.priceMax) } : {}),
		hashtags: f.hashtags ?? [],
		hashtagMatch: f.matchAllHashtags ? HashtagMatch.ALL : HashtagMatch.ANY,
		storeIds: f.storeIds ?? [],
		...(f.onSale ? { onSale: true } : {}),
	};
}

export function toProductCard(p: ProductSummary): ProductCard {
	const card = p.store;
	return {
		id: p.id,
		categoryId: p.categoryId,
		title: p.title,
		coverUrl: imageUri(p.coverImage, "card") ?? "",
		minPrice: minorNumber(p.minPrice),
		maxPrice: minorNumber(p.maxPrice),
		availability: p.availability,
		salesCount: p.salesCount,
		favoriteCount: p.favoriteCount,
		...(p.ratingAverage !== undefined
			? { ratingAverage: p.ratingAverage }
			: {}),
		reviewCount: p.reviewCount,
		...(p.compareAtMinPrice !== undefined
			? { compareAtMinPrice: minorNumber(p.compareAtMinPrice) }
			: {}),
		...(p.compareAtMaxPrice !== undefined
			? { compareAtMaxPrice: minorNumber(p.compareAtMaxPrice) }
			: {}),
		...(p.singleSkuId ? { singleSkuId: p.singleSkuId } : {}),
		...(card && card.status === StoreCardStatus.OPEN
			? {
					store: {
						id: card.id,
						storeCode: card.storeCode,
						name: card.name?.trim() ?? "",
						regionCode: card.regionCode,
						locality: card.locality,
						logoUrl: imageUri(card.logo, "avatar") ?? "",
					},
				}
			: {}),
	};
}

export async function listCategories(
	opts: CatalogReadOptions = {},
): Promise<CatalogCategory[]> {
	const { client, call } = split(opts);
	const res = await client.listCategories({}, call);
	const map = (c: {
		id: string;
		name: string;
		children: typeof res.categories;
	}): CatalogCategory => ({
		id: c.id,
		name: c.name,
		children: c.children.map(map),
	});
	return res.categories.map(map);
}

export async function listCollectionProducts(
	params: {
		collectionId: string;
		pageSize?: number;
		pageToken?: string;
	},
	opts: CatalogReadOptions = {},
): Promise<ProductCardPage> {
	const { client, call } = split(opts);
	const res = await client.listCollectionProducts(
		{
			collectionId: params.collectionId,
			pageSize: params.pageSize ?? 0,
			pageToken: params.pageToken ?? "",
		},
		call,
	);
	return {
		items: res.products.map(toProductCard),
		nextPageToken: res.nextPageToken,
	};
}

export async function searchProducts(
	params: {
		query?: string;
		filter?: ProductListFilter;
		sort?: ProductSort;
		pageSize?: number;
		pageToken?: string;
	},
	opts: CatalogReadOptions = {},
): Promise<ProductSearchPage> {
	const { client, call } = split(opts);
	const res = await client.searchProducts(
		{
			query: params.query ?? "",
			filter: toFilter(params.filter),
			sort: params.sort ?? ProductSort.UNSPECIFIED,
			pageSize: params.pageSize ?? 0,
			pageToken: params.pageToken ?? "",
		},
		call,
	);
	return {
		items: res.products.map(toProductCard),
		nextPageToken: res.nextPageToken,
		priceFilterCurrencyCode: res.priceFilterCurrencyCode,
		total: res.totalSize,
		totalIsLowerBound: res.totalSizeIsLowerBound,
	};
}

export async function getProductFilterOptions(
	params: { query?: string; filter?: ProductListFilter },
	opts: CatalogReadOptions = {},
): Promise<ProductFilterOptions> {
	const { client, call } = split(opts);
	const res = await client.getProductFilterOptions(
		{ query: params.query ?? "", filter: toFilter(params.filter) },
		call,
	);
	return {
		categoryCounts: Object.fromEntries(
			res.categories.map((c) => [c.categoryId, c.productCount]),
		),
		onSaleCount: res.onSaleProductCount,
		...(res.minPrice ? { minPrice: res.minPrice } : {}),
		...(res.maxPrice ? { maxPrice: res.maxPrice } : {}),
		total: { size: res.totalSize, isLowerBound: res.totalSizeIsLowerBound },
	};
}

export async function getProduct(
	productId: string,
	opts: CatalogReadOptions = {},
): Promise<Product | null> {
	const { client, call } = split(opts);
	try {
		const res = await client.getProduct({ productId }, call);
		return res.product ?? null;
	} catch (err) {
		if (ConnectError.from(err).code === Code.NotFound) return null;
		throw err;
	}
}

export async function suggestProductNames(
	query: string,
	maxResults: number,
	opts: CatalogReadOptions = {},
): Promise<string[]> {
	const { client, call } = split(opts);
	const res = await client.suggestProductNames({ query, maxResults }, call);
	return res.names;
}

function toHashtagStat(h: {
	name: string;
	display: string;
	productCount: bigint;
}): HashtagStat {
	return {
		name: h.name,
		display: h.display,
		productCount: Number(h.productCount),
	};
}

export async function suggestHashtags(
	query: string,
	params: { contains?: boolean; maxResults?: number } = {},
	opts: CatalogReadOptions = {},
): Promise<HashtagStat[]> {
	const { client, call } = split(opts);
	const res = await client.suggestHashtags(
		{
			query,
			contains: params.contains ?? false,
			maxResults: params.maxResults ?? 0,
		},
		call,
	);
	return res.hashtags.map(toHashtagStat);
}

export async function trendingHashtags(
	maxResults: number,
	opts: CatalogReadOptions = {},
): Promise<HashtagStat[]> {
	const { client, call } = split(opts);
	const res = await client.suggestTrendingHashtags({ maxResults }, call);
	return res.hashtags.map(toHashtagStat);
}
