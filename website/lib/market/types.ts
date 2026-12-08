export interface MarketProductItem {
	id: string;
	name: string;
	image: string;
	sellerName: string;

	sellerAvatar?: string;
	sellerId?: string;

	sellerStoreCode?: string;
	origin: string;
	price: string;
	originalPrice?: string;
	isOnSale: boolean;
	hashtags: string[];

	categoryId?: string;
	categoryName?: string;
	unit: string;
	rating: number | null;
	reviews: number;
	href: string;

	priceValue: number;
	createdAt: number;
	salesCount: number;

	stock?: number;

	isFavorited?: boolean;

	favoriteCount?: number;

	isRestockSubscribed?: boolean;
}
