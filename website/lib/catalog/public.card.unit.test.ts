import { create } from "@bufbuild/protobuf";
import {
	ProductAvailability,
	ProductSummarySchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it } from "vitest";
import { toProductCard } from "./public";

describe("toProductCard", () => {
	it("carries the compare-at range and the single SKU", () => {
		const card = toProductCard(
			create(ProductSummarySchema, {
				id: "p1",
				title: "高山茶",
				availability: ProductAvailability.IN_STOCK,
				minPrice: BigInt(300),
				maxPrice: BigInt(500),
				compareAtMinPrice: BigInt(400),
				compareAtMaxPrice: BigInt(650),
				defaultSkuId: "s1",
			}),
		);
		expect(card).toMatchObject({
			compareAtMinPrice: 400,
			compareAtMaxPrice: 650,
			defaultSkuId: "s1",
			availability: ProductAvailability.IN_STOCK,
		});
	});

	it("leaves them unset when the summary has none", () => {
		const card = toProductCard(
			create(ProductSummarySchema, {
				id: "p2",
				minPrice: BigInt(1),
				maxPrice: BigInt(1),
			}),
		);
		expect(card.compareAtMinPrice).toBeUndefined();
		expect(card.compareAtMaxPrice).toBeUndefined();
		expect(card.defaultSkuId).toBeUndefined();
	});
});
