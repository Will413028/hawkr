import {
	type HomeBlock,
	HomeBlockKind,
} from "@hawkr/api/gen/hawkr/discovery/v1alpha1/discovery_pb";
import {
	listCollectionProducts,
	ProductAvailability,
	type ProductCard,
	toProductCard,
} from "@/lib/catalog/public";
import type {
	HomeMerchantItem,
	RecommendedStore,
} from "@/lib/discovery/recommended";
import type { AppLocale } from "@/lib/intl/locales";
import { localizeHref } from "@/lib/intl/navigation";
import { productCardToItem } from "@/lib/market/productItem";
import type { MarketProductItem } from "@/lib/market/types";
import { storeLocation } from "@/lib/seller/store-location";
import { sellerPath } from "@/lib/seo/urls";

type HomeBlockInput = Omit<
	Pick<
		HomeBlock,
		"position" | "kind" | "collectionId" | "title" | "intro" | "nextPageToken"
	>,
	"kind"
> & { kind: HomeBlockKind; products: ProductCard[] };

export type HomeCollectionBlock = {
	kind: "COLLECTION";
	position: number;
	collectionId: string;
	title: string;
	intro: string;
	products: MarketProductItem[];
	nextPageToken: string;
};

export type HomeRecommendedSellersBlock = {
	kind: "RECOMMENDED_SELLERS";
	position: number;
	title: string;
	intro: string;
};

export type HomePostsBlock = {
	kind: "POSTS";
	position: number;
	title: string;
	intro: string;
};

export type HomeRenderableBlock =
	| HomeCollectionBlock
	| HomeRecommendedSellersBlock
	| HomePostsBlock;

export interface HomeBlocksResponse {
	blocks: HomeBlockInput[];
	partial: boolean;
}

export function homeItemListProductIds(
	blocks: readonly HomeRenderableBlock[],
): string[] {
	const seen = new Set<string>();
	const productIds: string[] = [];
	for (const block of blocks) {
		if (block.kind !== "COLLECTION") continue;
		for (const product of block.products) {
			if (seen.has(product.id)) continue;
			seen.add(product.id);
			productIds.push(product.id);
		}
	}
	return productIds;
}

export function homeCollectionProducts(
	pages: readonly { products: readonly MarketProductItem[] }[],
): MarketProductItem[] {
	const seen = new Set<string>();
	return pages
		.flatMap((page) => page.products)
		.filter((product) => {
			if (seen.has(product.id)) return false;
			seen.add(product.id);
			return true;
		});
}

export function homeCollectionPageFingerprint(
	block: Pick<HomeCollectionBlock, "products" | "nextPageToken">,
): string {
	return JSON.stringify([block.products, block.nextPageToken]);
}

export async function loadHomeSectionOrHide<T>(
	read: () => Promise<T>,
): Promise<T | null> {
	try {
		return await read();
	} catch {
		return null;
	}
}

export function toHomeProductItem(product: ProductCard): MarketProductItem {
	const item = productCardToItem(product);
	if (product.availability !== ProductAvailability.IN_STOCK) {
		delete item.singleSkuId;
	}
	return item;
}

export function homeBlocksResponseFromRpc(response: {
	blocks: HomeBlock[];
	partial: boolean;
}): HomeBlocksResponse {
	return {
		partial: response.partial,
		blocks: response.blocks.map((block) => ({
			position: block.position,
			kind: block.kind,
			...(block.collectionId ? { collectionId: block.collectionId } : {}),
			title: block.title,
			intro: block.intro,
			products: block.products.map(toProductCard),
			nextPageToken: block.nextPageToken,
		})),
	};
}

export function toHomeMerchantItem(store: RecommendedStore): HomeMerchantItem {
	const location = storeLocation(store);
	const place = location ? `${location.city} ${location.district}` : "";
	return {
		id: store.id,
		name: store.name,
		location: place,
		image: store.coverUrl,
		logo_url: store.logoUrl,
		rating: store.ratingAverage,
		reviewCount: store.reviewCount,
		followers: store.followerCount,
		href: sellerPath(store.storeCode),
	};
}

export function buildHomeBlocks(
	blocks: readonly HomeBlockInput[],
): HomeRenderableBlock[] {
	return blocks.flatMap((block): HomeRenderableBlock[] => {
		if (block.kind === HomeBlockKind.COLLECTION) {
			if (!block.collectionId) return [];
			return [
				{
					kind: "COLLECTION",
					position: block.position,
					collectionId: block.collectionId,
					title: block.title,
					intro: block.intro,
					products: block.products.map(toHomeProductItem),
					nextPageToken: block.nextPageToken,
				},
			];
		}
		if (block.kind === HomeBlockKind.RECOMMENDED_SELLERS) {
			return [
				{
					kind: "RECOMMENDED_SELLERS",
					position: block.position,
					title: block.title,
					intro: block.intro,
				},
			];
		}
		if (block.kind === HomeBlockKind.POSTS) {
			return [
				{
					kind: "POSTS",
					position: block.position,
					title: block.title,
					intro: block.intro,
				},
			];
		}
		return [];
	});
}

export async function loadNextCollectionPage(
	block: Pick<HomeCollectionBlock, "collectionId" | "nextPageToken">,
	locale: AppLocale,
	list: typeof listCollectionProducts = listCollectionProducts,
	signal?: AbortSignal,
): Promise<{ products: MarketProductItem[]; nextPageToken: string }> {
	const page = await list(
		{
			collectionId: block.collectionId,
			pageToken: block.nextPageToken,
			pageSize: 20,
		},
		{ locale, ...(signal ? { signal } : {}) },
	);
	return {
		products: page.items.map(toHomeProductItem),
		nextPageToken: page.nextPageToken,
	};
}

export function homeCategoryHref(
	categoryId: string,
	locale: AppLocale,
): string {
	return localizeHref(
		`/market/products?categories=${encodeURIComponent(categoryId)}`,
		locale,
	);
}
