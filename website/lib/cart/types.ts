export interface CartItemWire {
	skuId: string;
	name: string;
	price: string;
	quantity: string;
	status?: string;

	imageKey?: string;
	imageUrl?: string;
	specName?: string;
	productId?: string | number;
	stockQty?: string;
	purchasable?: boolean;
	unavailableReason?: string;
	image?: string;
	unit?: string;
	href?: string;
}

export interface CartGroupWire {
	storeId?: string;

	storeCode?: string;
	sellerName: string;

	logoUrl?: string;
	sellerCity?: string;
	sellerDistrict?: string;
	items: CartItemWire[];
}

export interface CartSummary {
	groups: CartGroupWire[];
	totalItems: number;
	estimatedTotalAmount: string;
}

export interface CartItem {
	id: string;
	skuId: string;
	productId?: string | number;
	name: string;
	price: string;
	priceValue: number;
	listPrice?: number;
	quantity: number;
	status?: string;
	image?: string;
	unit?: string;
	sellerName?: string;
	sellerStoreId?: string;

	sellerStoreCode?: string;
	sellerLogoUrl?: string;
	sellerCity?: string;
	sellerDistrict?: string;
	href?: string;
	stockQty?: number;
	purchasable?: boolean;
	unavailableReason?: string;
}

export function parsePriceValue(price?: string): number {
	if (!price) return 0;
	const numeric = String(price).replace(/[^\d.]/g, "");
	return Number(numeric || 0);
}

export function flattenGroups(groups: CartGroupWire[]): CartItem[] {
	const out: CartItem[] = [];
	for (const g of groups) {
		for (const it of g.items) {
			const productId = it.productId;
			const href =
				it.href ??
				(productId != null && productId !== ""
					? `/products/${productId}`
					: undefined);
			const stock = Number(it.stockQty);
			const rawList = (it as unknown as Record<string, unknown>).listPrice;
			const listPrice = Number(String(rawList ?? "").replace(/[^\d.]/g, ""));
			out.push({
				id: it.skuId,
				skuId: it.skuId,
				productId,
				name: it.name,
				price: it.price,
				priceValue: parsePriceValue(it.price),
				listPrice:
					Number.isFinite(listPrice) && listPrice > 0 ? listPrice : undefined,
				quantity: Number(it.quantity) || 0,
				status: it.status,
				image: it.imageKey ?? it.image,
				unit: it.specName ?? it.unit,
				sellerName: g.sellerName,
				sellerStoreId: g.storeId,
				sellerStoreCode: g.storeCode?.trim() || undefined,
				sellerLogoUrl: g.logoUrl?.trim() || undefined,
				sellerCity: g.sellerCity,
				sellerDistrict: g.sellerDistrict,
				href,
				stockQty: Number.isFinite(stock) ? stock : undefined,
				purchasable: it.purchasable !== false,
				unavailableReason: it.unavailableReason,
			});
		}
	}
	return out;
}

export function groupBySeller(items: CartItem[]): CartGroupWire[] {
	const map = new Map<string, CartGroupWire>();
	for (const it of items) {
		const key = it.sellerStoreId ?? it.sellerName ?? "unknown";
		const existing = map.get(key);
		const wireItem: CartItemWire = {
			skuId: it.skuId,
			name: it.name,
			price: it.price,
			quantity: String(it.quantity),
			status: it.status,
			imageUrl: it.image,
			specName: it.unit,
			productId: it.productId,
			href: it.href,
			stockQty:
				typeof it.stockQty === "number" ? String(it.stockQty) : undefined,
		};
		if (existing) {
			existing.items.push(wireItem);
		} else {
			map.set(key, {
				storeId: it.sellerStoreId ?? "",
				storeCode: it.sellerStoreCode,
				sellerName: it.sellerName ?? "",
				items: [wireItem],
			});
		}
	}
	return Array.from(map.values());
}
