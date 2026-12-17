import { create } from "@bufbuild/protobuf";
import {
	ProductAvailability,
	ProductSchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	StoreCardSchema,
	StoreCardStatus,
} from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { describe, expect, it } from "vitest";
import { twd } from "@/tests/helpers/money";
import { categoryTrail, isProductId, productDetailView } from "./detailView";

const tree = [
	{
		id: "fruit",
		name: "水果",
		children: [
			{
				id: "citrus",
				name: "柑橘",
				children: [{ id: "pomelo", name: "文旦", children: [] }],
			},
		],
	},
	{ id: "veg", name: "蔬菜", children: [] },
];

describe("categoryTrail", () => {
	it("walks from the root to the leaf", () => {
		expect(categoryTrail(tree, "pomelo").map((c) => c.name)).toEqual([
			"水果",
			"柑橘",
			"文旦",
		]);
		expect(categoryTrail(tree, "veg").map((c) => c.id)).toEqual(["veg"]);
	});

	it("is empty for an id outside the tree", () => {
		expect(categoryTrail(tree, "gone")).toEqual([]);
	});
});

const product = (over: Parameters<typeof create<typeof ProductSchema>>[1]) =>
	create(ProductSchema, {
		id: "p1",
		title: "文旦",
		categoryId: "pomelo",
		...over,
	});

describe("productDetailView", () => {
	it("prices each SKU from the contract and marks a strike-through only above the price", () => {
		const view = productDetailView(
			product({
				skus: [
					{
						id: "a",
						option1: "大",
						option2: "禮盒",
						price: twd(500),
						compareAtPrice: twd(650),
						stockQty: 3,
						availability: ProductAvailability.IN_STOCK,
					},
					{
						id: "b",
						price: twd(400),
						compareAtPrice: twd(400),
						stockQty: 2,
						availability: ProductAvailability.OUT_OF_STOCK,
					},
				],
			}),
			tree,
		);
		expect(view.skus).toEqual([
			{
				id: "a",
				name: "大 / 禮盒",
				price: 500,
				listPrice: 650,
				stock: 3,
				availability: ProductAvailability.IN_STOCK,
			},
			{
				id: "b",
				name: "",
				price: 400,
				stock: 2,
				availability: ProductAvailability.OUT_OF_STOCK,
			},
		]);
		expect(view.categoryTrail.map((c) => c.name)).toEqual([
			"水果",
			"柑橘",
			"文旦",
		]);
	});

	it("shows the store only while it is open and resolves its town", () => {
		const open = productDetailView(
			product({
				store: create(StoreCardSchema, {
					id: "s1",
					storeCode: "shop",
					name: " 果園 ",
					status: StoreCardStatus.OPEN,
					regionCode: "TW",
					administrativeArea: "63000",
					locality: "63000010",
				}),
			}),
			tree,
		);
		expect(open.store).toMatchObject({
			id: "s1",
			storeCode: "shop",
			name: "果園",
		});
		expect(open.store?.location).toMatch(/^臺北市/);

		const closed = productDetailView(
			product({
				store: create(StoreCardSchema, {
					id: "s1",
					status: StoreCardStatus.CLOSED,
				}),
			}),
			tree,
		);
		expect(closed.store).toBeUndefined();
	});

	it("keeps gallery images, hashtags for display and the rating only when present", () => {
		const view = productDetailView(
			product({
				gallery: [{ image: { uriTemplate: "https://m/i/{preset}/a.jpg" } }, {}],
				hashtags: [{ name: "pomelo", display: "Pomelo" }],
				reviewCount: 0,
			}),
			tree,
		);
		expect(view.images.map((i) => i.uriTemplate)).toEqual([
			"https://m/i/{preset}/a.jpg",
		]);
		expect(view.tags).toEqual(["Pomelo"]);
		expect("ratingAverage" in view).toBe(false);
	});
});

describe("isProductId", () => {
	it("accepts lowercase UUIDs only", () => {
		expect(isProductId("0193f2a4-7b1c-7d2e-8f30-1a2b3c4d5e6f")).toBe(true);
		expect(isProductId("7495464541774413824")).toBe(false);
		expect(isProductId("0193F2A4-7B1C-7D2E-8F30-1A2B3C4D5E6F")).toBe(false);
		expect(isProductId("")).toBe(false);
	});
});
