import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import {
	SellerCatalogAppService,
	SkuSchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it, vi } from "vitest";
import { createStockRepo } from "./stock";

describe("stock repo", () => {
	it("SetStock carries quantity, expected quantity and request id", async () => {
		const setStock = vi.fn((req) => ({
			sku: create(SkuSchema, { id: req.skuId, stockQty: req.quantity }),
		}));
		const transport = createRouterTransport(({ service }) => {
			service(SellerCatalogAppService, { setStock });
		});
		const sku = await createStockRepo(transport).set({
			skuId: "s1",
			quantity: 9,
			expectedQuantity: 4,
			requestId: "r1",
		});
		expect(setStock.mock.calls[0][0]).toMatchObject({
			skuId: "s1",
			quantity: 9,
			expectedQuantity: 4,
			requestId: "r1",
		});
		expect(sku.stockQty).toBe(9);
	});

	it("AdjustStock carries the delta and request id", async () => {
		const adjustStock = vi.fn((req) => ({
			sku: create(SkuSchema, { id: req.skuId, stockQty: 5 }),
		}));
		const transport = createRouterTransport(({ service }) => {
			service(SellerCatalogAppService, { adjustStock });
		});
		await createStockRepo(transport).adjust({
			skuId: "s1",
			delta: -2,
			requestId: "r2",
		});
		expect(adjustStock.mock.calls[0][0]).toMatchObject({
			skuId: "s1",
			delta: -2,
			requestId: "r2",
		});
	});
});
