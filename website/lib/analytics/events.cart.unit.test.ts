import { create } from "@bufbuild/protobuf";
import {
	CartLineSchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { StoreCardSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { BuyerOrderSchema } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

const gtag = vi.hoisted(() => ({
	track: vi.fn(),
	setUserProperties: vi.fn(),
}));

vi.mock("./gtag", () => gtag);

import { twd } from "@/tests/helpers/money";
import {
	buildPurchaseParams,
	trackAddPaymentInfo,
	trackAddToCart,
	trackBeginCheckout,
	trackRemoveFromCart,
	trackViewItem,
} from "./events";

beforeEach(() => vi.clearAllMocks());

describe("cart analytics seller attribution", () => {
	it("tracks the added quantity and line price for an existing SKU", () => {
		const line = create(CartLineSchema, {
			skuId: "sku-1",
			productId: "product-1",
			title: "商品",
			quantity: 4,
			availableQuantity: 5,
			maxQuantity: 5,
			price: twd(25),
		});

		trackAddToCart(line, "海岸商店", 1);

		expect(gtag.track).toHaveBeenCalledWith("add_to_cart", {
			currency: "TWD",
			value: 25,
			items: [
				expect.objectContaining({
					item_id: "product-1",
					item_variant: "sku-1",
					item_brand: "海岸商店",
					quantity: 1,
					price: 25,
				}),
			],
		});
	});

	it("reports the currency given for view_item and omits value without one", () => {
		trackViewItem({ item_id: "p", item_name: "商品", price: 9 }, "USD");
		trackViewItem({ item_id: "p", item_name: "商品", price: 9 }, undefined);

		expect(gtag.track).toHaveBeenNthCalledWith(1, "view_item", {
			currency: "USD",
			value: 9,
			items: [{ item_id: "p", item_name: "商品", price: 9 }],
		});
		const [, withoutCurrency] = vi.mocked(gtag.track).mock.calls[1] ?? [];
		expect(withoutCurrency).not.toHaveProperty("currency");
		expect(withoutCurrency).not.toHaveProperty("value");
	});

	it("includes the seller name in remove, checkout, and payment items", () => {
		const line = create(CartLineSchema, {
			skuId: "sku-1",
			productId: "product-1",
			title: "商品",
			quantity: 1,
			availableQuantity: 2,
			maxQuantity: 2,
			maxQuantityMessage: {
				locale: "zh-TW",
				message: "這個商品規格目前只剩 2 件",
			},
			price: twd(10),
		});
		const group = create(CartStoreGroupSchema, {
			store: create(StoreCardSchema, { id: "store-1", name: "海岸商店" }),
			lines: [line],
			selectedSubtotal: twd(10),
		});

		trackRemoveFromCart(line, group.store?.name);
		trackBeginCheckout([line], { value: 10 }, [group]);
		trackAddPaymentInfo([line], { value: 10, paymentType: "stripe" }, [group]);

		for (const [event, payload] of vi.mocked(gtag.track).mock.calls) {
			if (
				event !== "remove_from_cart" &&
				event !== "begin_checkout" &&
				event !== "add_payment_info"
			) {
				continue;
			}
			const item = (payload.items as Array<Record<string, unknown>>)[0];
			expect(item?.item_brand).toBe("海岸商店");
			expect(item?.affiliation).toBe("海岸商店");
		}
		expect(gtag.track).toHaveBeenCalledTimes(3);
	});

	it("reports the purchase currency it is given and sends value only with it", () => {
		const order = create(BuyerOrderSchema, {
			orderNo: "O1",
			amounts: { payableAmount: twd(980), shippingFee: twd(80) },
		});
		expect(buildPurchaseParams(order, "USD").currency).toBe("USD");
		const withoutCurrency = buildPurchaseParams(order, undefined);
		expect(withoutCurrency).not.toHaveProperty("currency");
		expect(withoutCurrency).not.toHaveProperty("value");
		expect(withoutCurrency).not.toHaveProperty("shipping");
	});
});
