import {
	ProductAvailability,
	ProductStatus,
	type SellerProduct,
	type SellerProductSummary,
	type Sku,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	categoryTrail,
	type DetailStore,
	type ProductDetailView,
} from "@/features/product/detailView";
import type { CatalogCategory } from "@/lib/catalog/public";
import { productCardToItem } from "@/lib/market/productItem";
import type { MarketProductItem } from "@/lib/market/types";
import { imageUri } from "@/lib/media/image";
import { minorNumber } from "@/lib/money/minor-units";
import type { ProductFilter } from "@/lib/products/repo";
import { type PublicStoreView, storeViewOf } from "./public-store";
import { hasCapability, type MyStore } from "./store";

export function storeCanBePublic(my: MyStore | null | undefined): boolean {
	return hasCapability(my, SellerCapability.PUBLIC_LISTING);
}

export function storefrontViewOfMyStore(
	my: MyStore | null | undefined,
): PublicStoreView | null {
	const store = my?.store;
	if (!store?.id) return null;
	return storeViewOf(
		{
			id: store.id,
			storeCode: store.storeCode,
			storeName: store.storeName,
			description: store.description,
			prize: store.prize,
			websiteUrl: store.websiteUrl,
			logo: store.logo,
			coverImage: store.coverImage,
			regionCode: store.address?.regionCode ?? "",
			locality: store.address?.locality ?? "",
		},
		my?.stats,
	);
}

const PREVIEW_NOTICE_PUBLIC =
	"以下是買家看到的店面樣子。預覽期間不會送出訂閱、聊天、收藏、按讚、留言、分享或購買操作。";
const PREVIEW_NOTICE_NOT_PUBLIC =
	"你的店家還沒公開，買家目前看不到這個店面。以下是公開後買家會看到的樣子。";

export function previewNoticeText(canBePublic: boolean): string {
	return canBePublic ? PREVIEW_NOTICE_PUBLIC : PREVIEW_NOTICE_NOT_PUBLIC;
}

export const PREVIEW_REVIEWS_UNAVAILABLE =
	"店家公開後，買家的評價會顯示在這裡。";
export const PREVIEW_MESSAGES_UNAVAILABLE =
	"店家公開後，買家的迴響會顯示在這裡。";

export const PREVIEW_PRODUCT_FILTER: ProductFilter = {
	status: ProductStatus.ACTIVE,
};

export function previewProductItem(
	product: SellerProductSummary,
	store: PublicStoreView,
): MarketProductItem {
	return productCardToItem({
		id: product.id,
		categoryId: product.categoryId,
		title: product.title,
		coverUrl: imageUri(product.coverImage, "card") ?? "",
		minPrice: minorNumber(product.minPrice),
		maxPrice: minorNumber(product.maxPrice),
		availability:
			product.totalStock > 0
				? ProductAvailability.IN_STOCK
				: ProductAvailability.OUT_OF_STOCK,
		salesCount: product.salesCount,
		favoriteCount: product.favoriteCount,
		...(product.ratingAverage !== undefined
			? { ratingAverage: product.ratingAverage }
			: {}),
		reviewCount: product.reviewCount,
		...(product.compareAtMinPrice !== undefined
			? { compareAtMinPrice: minorNumber(product.compareAtMinPrice) }
			: {}),
		...(product.compareAtMaxPrice !== undefined
			? { compareAtMaxPrice: minorNumber(product.compareAtMaxPrice) }
			: {}),
		store: {
			id: store.storeId,
			storeCode: store.storeCode,
			name: store.name,
			regionCode: "",
			locality: "",
			logoUrl: store.logo_url,
		},
	});
}

export function previewStoreStats(store: PublicStoreView): {
	sellerStats: { avgRating: number; totalCount: number } | null;
	followerStats: { followers: number } | null;
} {
	return {
		sellerStats:
			store.ratingAverage !== undefined && store.reviewCount !== undefined
				? { avgRating: store.ratingAverage, totalCount: store.reviewCount }
				: null,
		followerStats:
			store.followerCount !== undefined
				? { followers: store.followerCount }
				: null,
	};
}

function previewSkuAvailability(
	product: SellerProduct,
	sku: Sku,
): ProductAvailability {
	if (product.status !== ProductStatus.DRAFT) return sku.availability;
	return sku.stockQty > 0
		? ProductAvailability.IN_STOCK
		: ProductAvailability.OUT_OF_STOCK;
}

export function previewSellerRecord(store: PublicStoreView) {
	return {
		storeId: store.storeId,
		storeCode: store.storeCode,
		name: store.name,
		logoUrl: store.logo_url,
		city: store.city,
		district: store.district,
	};
}

export function sellerProductPreviewView(
	product: SellerProduct,
	categories: readonly CatalogCategory[],
	store: DetailStore | undefined,
): ProductDetailView {
	return {
		title: product.title,
		categoryTrail: categoryTrail(categories, product.categoryId),
		images: product.gallery.flatMap((g) => (g.image ? [g.image] : [])),
		tags: product.hashtags.map((h) => h.display),
		...(store ? { store } : {}),
		...(product.ratingAverage !== undefined
			? { ratingAverage: product.ratingAverage }
			: {}),
		reviewCount: product.reviewCount,
		skus: product.skus.map((s) => {
			const price = minorNumber(s.price);
			const compareAt =
				s.compareAtPrice !== undefined ? minorNumber(s.compareAtPrice) : 0;
			return {
				id: s.id,
				name: [s.option1, s.option2].filter(Boolean).join(" / "),
				price,
				...(compareAt > price ? { listPrice: compareAt } : {}),
				stock: s.stockQty,
				availability: previewSkuAvailability(product, s),
			};
		}),
		description: product.description,
	};
}
