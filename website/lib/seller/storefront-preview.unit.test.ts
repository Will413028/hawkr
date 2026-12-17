import { create } from "@bufbuild/protobuf";
import {
	ProductAvailability,
	ProductStatus,
	SellerProductSchema,
	SellerProductSummarySchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { ImageSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import {
	GetMyStoreResponseSchema,
	SellerCapability,
	SellerRequirement,
	StoreSchema,
	StoreStatsSchema,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { describe, expect, it } from "vitest";
import { twd } from "@/tests/helpers/money";
import { activeStatuses, publicListingStatus } from "./capability-fixtures";
import {
	PREVIEW_PRODUCT_FILTER,
	previewProductItem,
	previewStoreStats,
	sellerProductPreviewView,
	storeCanBePublic,
	storefrontViewOfMyStore,
} from "./storefront-preview";

function myStore(
	capabilities: ReturnType<typeof publicListingStatus>[],
	stats?: {
		followerCount?: number;
		reviewCount?: number;
		ratingAverage?: number;
	},
) {
	return create(GetMyStoreResponseSchema, {
		store: create(StoreSchema, {
			id: "700",
			storeCode: "123456",
			storeName: "預覽店",
			description: "簡介",
		}),
		capabilities,
		...(stats ? { stats: create(StoreStatsSchema, stats) } : {}),
	});
}

describe("storeCanBePublic", () => {
	it("is true only when PUBLIC_LISTING is active", () => {
		expect(storeCanBePublic(myStore([publicListingStatus([])]))).toBe(true);
		expect(
			storeCanBePublic(
				myStore([publicListingStatus([SellerRequirement.ONBOARDING_COMPLETE])]),
			),
		).toBe(false);
	});

	it("is false when the capability is not reported or there is no store", () => {
		expect(
			storeCanBePublic(
				myStore(activeStatuses([SellerCapability.PRODUCT_MANAGE])),
			),
		).toBe(false);
		expect(storeCanBePublic(null)).toBe(false);
	});
});

describe("storefrontViewOfMyStore", () => {
	it("carries GetMyStore stats through and leaves unset stats unset", () => {
		const full = storefrontViewOfMyStore(
			myStore([], { followerCount: 7, reviewCount: 0 }),
		);
		expect(full).toMatchObject({
			storeId: "700",
			storeCode: "123456",
			name: "預覽店",
			followerCount: 7,
			reviewCount: 0,
		});
		expect(full).not.toHaveProperty("ratingAverage");
		expect(storefrontViewOfMyStore(null)).toBeNull();
	});
});

describe("preview products", () => {
	const store = storefrontViewOfMyStore(myStore([]));
	if (!store) throw new Error("fixture");

	it("lists only ACTIVE products", () => {
		expect(PREVIEW_PRODUCT_FILTER).toEqual({ status: ProductStatus.ACTIVE });
	});

	it("converts a seller list row into what the market card takes", () => {
		const card = previewProductItem(
			create(SellerProductSummarySchema, {
				id: "c0a8",
				title: "青菜",
				minPrice: twd(80),
				maxPrice: twd(80),
				compareAtMinPrice: twd(100),
				compareAtMaxPrice: twd(100),
				totalStock: 5,
				coverImage: create(ImageSchema, {
					uriTemplate: "https://m.example.com/i/{preset}/a.jpg",
				}),
			}),
			store,
		);
		expect(card).toMatchObject({
			id: "c0a8",
			name: "青菜",
			image: "https://m.example.com/i/card/a.jpg",
			sellerName: "預覽店",
			sellerStoreCode: "123456",
			isOnSale: true,
			availability: ProductAvailability.IN_STOCK,
			href: "/products/c0a8",
		});
	});

	it("marks a row with no stock as out of stock", () => {
		const card = previewProductItem(
			create(SellerProductSummarySchema, {
				id: "p",
				totalStock: 0,
				minPrice: twd(1),
				maxPrice: twd(1),
			}),
			store,
		);
		expect(card.availability).toBe(ProductAvailability.OUT_OF_STOCK);
	});

	it("derives the seller card stats only from stats the store actually has", () => {
		expect(previewStoreStats(store)).toEqual({
			sellerStats: null,
			followerStats: null,
		});
		expect(
			previewStoreStats({
				...store,
				ratingAverage: 4.5,
				reviewCount: 3,
				followerCount: 8,
			}),
		).toEqual({
			sellerStats: { avgRating: 4.5, totalCount: 3 },
			followerStats: { followers: 8 },
		});
	});
});

describe("sellerProductPreviewView", () => {
	const categories = [
		{
			id: "c1",
			name: "蔬果",
			children: [{ id: "c2", name: "葉菜", children: [] }],
		},
	];

	function product(status: ProductStatus) {
		return create(SellerProductSchema, {
			id: "p1",
			categoryId: "c2",
			title: "青菜",
			status,
			reviewCount: 2,
			hashtags: [{ name: "vege", display: "Vege" }],
			skus: [
				{
					id: "s1",
					option1: "大",
					option2: "紅",
					price: twd(80),
					compareAtPrice: twd(100),
					stockQty: 5,
					availability: ProductAvailability.DISCONTINUED,
				},
				{
					id: "s2",
					option1: "小",
					price: twd(60),
					stockQty: 0,
					availability: ProductAvailability.DISCONTINUED,
				},
			],
		});
	}

	it("maps the seller product onto the detail view", () => {
		const view = sellerProductPreviewView(
			product(ProductStatus.ACTIVE),
			categories,
			undefined,
		);
		expect(view).toMatchObject({
			title: "青菜",
			categoryTrail: [
				{ id: "c1", name: "蔬果" },
				{ id: "c2", name: "葉菜" },
			],
			tags: ["Vege"],
			reviewCount: 2,
		});
		expect(view.skus[0]).toMatchObject({
			id: "s1",
			name: "大 / 紅",
			price: 80,
			listPrice: 100,
			stock: 5,
		});
		expect(view.store).toBeUndefined();
	});

	it("draft preview never shows the discontinued state", () => {
		const view = sellerProductPreviewView(
			product(ProductStatus.DRAFT),
			categories,
			undefined,
		);
		expect(view.skus.map((sku) => sku.availability)).toEqual([
			ProductAvailability.IN_STOCK,
			ProductAvailability.OUT_OF_STOCK,
		]);
	});

	it("keeps the server availability for active and archived products", () => {
		for (const status of [ProductStatus.ACTIVE, ProductStatus.ARCHIVED]) {
			const view = sellerProductPreviewView(product(status), categories, {
				id: "700",
				storeCode: "123456",
				name: "預覽店",
				location: "",
			});
			expect(view.skus.map((sku) => sku.availability)).toEqual([
				ProductAvailability.DISCONTINUED,
				ProductAvailability.DISCONTINUED,
			]);
			expect(view.store?.id).toBe("700");
		}
	});
});
