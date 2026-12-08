export interface MarketProductItem {
	id: string;
	name: string;
	image: string;
	sellerName: string;

	sellerAvatar?: string;
	sellerId?: string;

	sellerStoreCode?: string;
	price: string;
	originalPrice?: string;
	isOnSale: boolean;

	categoryId?: string;
	categoryName?: string;
	rating: number | null;
	reviews: number;
	href: string;

	priceValue: number;
	salesCount: number;

	available: boolean;

	defaultSkuId?: string;

	isFavorited?: boolean;

	favoriteCount?: number;
}
