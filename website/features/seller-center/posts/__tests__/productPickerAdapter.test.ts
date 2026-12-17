import { create } from "@bufbuild/protobuf";
import { SellerProductSummarySchema } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { ImageSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import { describe, expect, it } from "vitest";
import { twd } from "@/tests/helpers/money";
import {
	mapProductSummaries,
	mapProductSummary,
} from "../productPickerAdapter";

function summary(
	init: Parameters<typeof create<typeof SellerProductSummarySchema>>[1],
) {
	return create(SellerProductSummarySchema, init);
}

describe("mapProductSummary", () => {
	it("maps id, title, cover thumbnail and a single price", () => {
		const row = mapProductSummary(
			summary({
				id: "c0a8",
				title: "青菜",
				minPrice: twd(80),
				maxPrice: twd(80),
				coverImage: create(ImageSchema, {
					uriTemplate: "https://m.example.com/i/{preset}/a.jpg",
				}),
			}),
		);
		expect(row).toEqual({
			id: "c0a8",
			name: "青菜",
			imageUrl: "https://m.example.com/i/thumb/a.jpg",
			price: { effectiveText: "NT$ 80", isOnSale: false },
		});
	});

	it("shows a price range and the compare-at range when on sale", () => {
		const row = mapProductSummary(
			summary({
				id: "p",
				title: "茶",
				minPrice: twd(80),
				maxPrice: twd(120),
				compareAtMinPrice: twd(100),
				compareAtMaxPrice: twd(150),
			}),
		);
		expect(row.price).toEqual({
			effectiveText: "NT$ 80 – 120",
			originalText: "NT$ 100 – 150",
			isOnSale: true,
		});
		expect(row.imageUrl).toBeUndefined();
	});

	it("keeps list order", () => {
		const rows = mapProductSummaries([
			summary({
				id: "a",
				title: "A",
				minPrice: twd(1),
				maxPrice: twd(1),
			}),
			summary({
				id: "b",
				title: "B",
				minPrice: twd(2),
				maxPrice: twd(2),
			}),
		]);
		expect(rows.map((r) => r.id)).toEqual(["a", "b"]);
	});
});
