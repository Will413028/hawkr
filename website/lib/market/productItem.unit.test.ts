import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it } from "vitest";
import type { ProductCard } from "@/lib/catalog/public";
import { productCardToItem } from "./productItem";

const base: ProductCard = {
	id: "p1",
	categoryId: "c1",
	title: "高山茶",
	coverUrl: "https://img/p1",
	minPrice: 300,
	maxPrice: 500,
	availability: ProductAvailability.IN_STOCK,
	salesCount: 4,
	favoriteCount: 2,
	reviewCount: 0,
	store: {
		id: "1001",
		storeCode: "shop1",
		name: "茶園",
		regionCode: "",
		locality: "",
		logoUrl: "",
	},
};

describe("productCardToItem", () => {
	it("shows the price range and no strikethrough without a compare-at price", () => {
		const item = productCardToItem(base);
		expect(item.price).toBe("NT$ 300 – 500");
		expect(item.isOnSale).toBe(false);
		expect(item.originalPrice).toBeUndefined();
		expect(item.singleSkuId).toBeUndefined();
		expect(item.sellerStoreCode).toBe("shop1");
		expect(item.href).toBe("/products/p1");
	});

	it("strikes through the compare-at range and carries the single SKU", () => {
		const item = productCardToItem({
			...base,
			compareAtMinPrice: 400,
			compareAtMaxPrice: 650,
			singleSkuId: "s1",
		});
		expect(item.isOnSale).toBe(true);
		expect(item.originalPrice).toBe("NT$ 400 – 650");
		expect(item.singleSkuId).toBe("s1");
	});

	it("marks a sold-out card unavailable", () => {
		expect(
			productCardToItem({
				...base,
				availability: ProductAvailability.OUT_OF_STOCK,
			}).availability,
		).toBe(ProductAvailability.OUT_OF_STOCK);
	});
});
