import { create } from "@bufbuild/protobuf";
import { RestockSubscriptionSchema } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

const client = vi.hoisted(() => ({
	subscribeRestock: vi.fn(async () => ({})),
	unsubscribeRestock: vi.fn(async () => ({})),
	listRestockSubscriptions: vi.fn(),
}));
vi.mock("../connect/buyer", () => ({ buyerAppClient: () => client }));

import {
	hasRestockSubscription,
	restockFromConnect,
	subscribeRestock,
	unsubscribeRestock,
} from "./repo";

describe("restock subscriptions repo", () => {
	beforeEach(() => vi.clearAllMocks());

	it("subscribe sends product_id and sku_id", async () => {
		await subscribeRestock("11", "22");
		expect(client.subscribeRestock).toHaveBeenCalledWith({
			productId: "11",
			skuId: "22",
		});
	});

	it("unsubscribe sends sku_id only", async () => {
		await unsubscribeRestock("22");
		expect(client.unsubscribeRestock).toHaveBeenCalledWith({ skuId: "22" });
	});

	it("list mapping keys the subscription by sku_id", () => {
		const item = restockFromConnect(
			create(RestockSubscriptionSchema, {
				skuId: "22",
				product: { id: "11" },
			}),
		);
		expect(item.skuId).toBe("22");
		expect(item.subscriptionId).toBe("22");
		expect(item.productId).toBe("11");
	});

	it("subscribe never substitutes the product id for the sku id", async () => {
		await subscribeRestock("product-1", "sku-2");
		const sent = client.subscribeRestock.mock.calls[0] as unknown[];
		expect(sent[0]).toEqual({ productId: "product-1", skuId: "sku-2" });
	});

	it("lookup matches the sku id, not the product id", async () => {
		client.listRestockSubscriptions.mockResolvedValueOnce({
			restockSubscriptions: [
				create(RestockSubscriptionSchema, {
					skuId: "sku-1",
					product: { id: "sku-2" },
				}),
			],
			nextPageToken: "",
		});
		expect(await hasRestockSubscription("sku-2")).toBe(false);
	});

	it("lookup follows pages until the sku is found", async () => {
		client.listRestockSubscriptions
			.mockResolvedValueOnce({
				restockSubscriptions: [
					create(RestockSubscriptionSchema, { skuId: "a" }),
				],
				nextPageToken: "next",
			})
			.mockResolvedValueOnce({
				restockSubscriptions: [
					create(RestockSubscriptionSchema, { skuId: "b" }),
				],
				nextPageToken: "",
			});
		expect(await hasRestockSubscription("b")).toBe(true);
		expect(client.listRestockSubscriptions).toHaveBeenLastCalledWith({
			pageToken: "next",
			pageSize: 100,
		});
	});
});
