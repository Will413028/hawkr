import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	GetProductResponseSchema,
	ProductAvailability,
	ProductSchema,
	SkuSchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { StoreCardSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

const getProduct = vi.hoisted(() => vi.fn());
vi.mock("@/lib/connect/catalog", () => ({
	catalogPublicClient: () => ({ getProduct }),
}));

import { resolveCartInputSku } from "./resolve";

const product = (skus: Parameters<typeof create<typeof SkuSchema>>[1][]) =>
	create(GetProductResponseSchema, {
		product: create(ProductSchema, {
			id: "p1",
			title: "茶葉",
			store: create(StoreCardSchema, { id: "s1", name: " 小店 " }),
			skus: skus.map((s) => create(SkuSchema, s)),
		}),
	});

beforeEach(() => {
	getProduct.mockReset();
});

describe("resolveCartInputSku", () => {
	it("keeps an input that already names its SKU", async () => {
		const input = { id: "k", skuId: "k", productId: "p1", name: "x" };
		expect(await resolveCartInputSku(input)).toBe(input);
		expect(getProduct).not.toHaveBeenCalled();
	});

	it("picks the first available SKU and fills the card from the product", async () => {
		getProduct.mockResolvedValue(
			product([
				{
					id: "k1",
					price: BigInt(100),
					availability: ProductAvailability.OUT_OF_STOCK,
				},
				{
					id: "k2",
					option1: "大",
					option2: "紅",
					price: BigInt(250),
					availability: ProductAvailability.IN_STOCK,
				},
			]),
		);
		const out = await resolveCartInputSku({ id: "p1", name: "" });
		expect(getProduct).toHaveBeenCalledWith(
			{ productId: "p1" },
			{ signal: undefined },
		);
		expect(out).toMatchObject({
			id: "k2",
			skuId: "k2",
			productId: "p1",
			name: "茶葉",
			price: "250",
			unit: "大 / 紅",
			sellerName: "小店",
			sellerStoreId: "s1",
			href: "/products/p1",
		});
	});

	it("falls back to the first SKU when none is available", async () => {
		getProduct.mockResolvedValue(
			product([
				{
					id: "k1",
					price: BigInt(100),
					availability: ProductAvailability.OUT_OF_STOCK,
				},
			]),
		);
		expect((await resolveCartInputSku({ id: "p1", name: "" })).skuId).toBe(
			"k1",
		);
	});

	it("rejects a product that is missing or has no SKU", async () => {
		getProduct.mockRejectedValueOnce(new ConnectError("gone", Code.NotFound));
		await expect(resolveCartInputSku({ id: "p1", name: "" })).rejects.toThrow(
			"沒有可購買規格",
		);
		getProduct.mockResolvedValueOnce(product([]));
		await expect(resolveCartInputSku({ id: "p1", name: "" })).rejects.toThrow(
			"沒有可購買規格",
		);
	});
});
