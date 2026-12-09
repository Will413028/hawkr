import { readFileSync } from "node:fs";
import { create } from "@bufbuild/protobuf";
import { CartSchema } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

const repository = vi.hoisted(() => ({
	addCartItem: vi.fn(),
	fetchCart: vi.fn(),
	removeCartItems: vi.fn(),
	setCartItemQuantity: vi.fn(),
}));

vi.mock("@/lib/cart/repo", () => repository);

import { addToCart } from "@/lib/cart";

const read = (file: string) =>
	readFileSync(new URL(file, import.meta.url), "utf8");

beforeEach(() => {
	vi.clearAllMocks();
	repository.addCartItem.mockResolvedValue(create(CartSchema, {}));
});

describe("cart Connect contract", () => {
	it("sends the resolved SKU in the AddCartItem request", async () => {
		await addToCart({
			id: "product-7",
			productId: "product-7",
			skuId: "sku-7-selected",
			name: "Product",
			quantity: 2,
		});

		expect(repository.addCartItem).toHaveBeenCalledWith({
			skuId: "sku-7-selected",
			quantity: 2,
		});
	});

	it("shows the localized not configured shipping preview", () => {
		const sellerGroup = read("./components/SellerGroupCard.tsx");
		expect(sellerGroup).toMatch(
			/fee\.case === "notConfigured"\s*\?\s*shippingText\("latestUnconfigured"\)/,
		);
	});

	it("uses the server message for unavailable cart lines", () => {
		const productTile = read("./components/CartProductTile.tsx");
		expect(productTile).toMatch(/item\.unavailability\?\.message\?\.message/);
	});
});
