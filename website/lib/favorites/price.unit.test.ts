import { create } from "@bufbuild/protobuf";
import { ProductCardSchema } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { describe, expect, it } from "vitest";
import { productCardPriceRange } from "./price";

describe("productCardPriceRange", () => {
	it("reads the bounds from Money", () => {
		const product = create(ProductCardSchema, {
			id: "9",
			minPrice: { currencyCode: "TWD", units: BigInt(20) },
			maxPrice: { currencyCode: "TWD", units: BigInt(30) },
		});
		expect(productCardPriceRange(product)).toEqual({ min: 20, max: 30 });
	});

	it("is zero for a card without a price", () => {
		expect(
			productCardPriceRange(create(ProductCardSchema, { id: "9" })),
		).toEqual({ min: 0, max: 0 });
		expect(productCardPriceRange(undefined)).toEqual({ min: 0, max: 0 });
	});

	it("refuses a max price in a currency it cannot show as TWD", () => {
		const product = create(ProductCardSchema, {
			id: "9",
			minPrice: { currencyCode: "TWD", units: BigInt(1) },
			maxPrice: { currencyCode: "USD", units: BigInt(1) },
		});
		expect(() => productCardPriceRange(product)).toThrow(MoneyError);
	});

	it("refuses a min price in a currency it cannot show as TWD", () => {
		const product = create(ProductCardSchema, {
			id: "9",
			minPrice: { currencyCode: "USD", units: BigInt(1) },
		});
		expect(() => productCardPriceRange(product)).toThrow(MoneyError);
	});
});
