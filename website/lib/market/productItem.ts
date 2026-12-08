import type { ProductCard } from "@/lib/catalog/public";
import { formatPriceRange } from "@/lib/products/pricing";
import type { MarketProductItem } from "./types";

export function productCardToItem(card: ProductCard): MarketProductItem {
	const onSale = card.compareAtMinPrice !== undefined;
	return {
		id: card.id,
		name: card.title,
		image: card.coverUrl,
		sellerName: card.store?.name ?? "",
		sellerAvatar: card.store?.logoUrl ?? "",
		sellerId: card.store?.id,
		sellerStoreCode: card.store?.storeCode,
		price: formatPriceRange(
			card.minPrice,
			card.maxPrice > card.minPrice ? card.maxPrice : undefined,
		),
		...(onSale
			? {
					originalPrice: formatPriceRange(
						card.compareAtMinPrice,
						card.compareAtMaxPrice !== undefined &&
							card.compareAtMaxPrice > (card.compareAtMinPrice ?? 0)
							? card.compareAtMaxPrice
							: undefined,
					),
				}
			: {}),
		isOnSale: onSale,
		categoryId: card.categoryId,
		rating: card.ratingAverage ?? null,
		reviews: card.reviewCount,
		href: `/products/${card.id}`,
		priceValue: card.minPrice,
		salesCount: card.salesCount,
		availability: card.availability,
		...(card.defaultSkuId ? { defaultSkuId: card.defaultSkuId } : {}),
		favoriteCount: card.favoriteCount,
	};
}
