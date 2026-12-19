import { create } from "@bufbuild/protobuf";
import { ListVisitsResponseSchema } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { beforeEach, describe, expect, it, vi } from "vitest";

const client = vi.hoisted(() => ({ listVisits: vi.fn() }));
vi.mock("../connect/buyer", () => ({ buyerAppClient: () => client }));

import { fetchHistory } from "./repo";

const twd = (units: number) => ({
	currencyCode: "TWD",
	units: BigInt(units),
});

describe("visits repo", () => {
	beforeEach(() => vi.clearAllMocks());

	it("reads the price range from Money", async () => {
		client.listVisits.mockResolvedValue(
			create(ListVisitsResponseSchema, {
				visits: [
					{ product: { id: "9", minPrice: twd(20), maxPrice: twd(30) } },
				],
			}),
		);
		const page = await fetchHistory();
		expect(page.items[0]).toMatchObject({ minPrice: "20", maxPrice: "30" });
	});

	it("shows 0 for a product that no longer exists and carries no price", async () => {
		client.listVisits.mockResolvedValue(
			create(ListVisitsResponseSchema, {
				visits: [{ product: { id: "9", deleted: true } }],
			}),
		);
		const page = await fetchHistory();
		expect(page.items[0]).toMatchObject({ minPrice: "0", maxPrice: "0" });
	});

	it("refuses a min price in a currency it cannot show as TWD", async () => {
		client.listVisits.mockResolvedValue(
			create(ListVisitsResponseSchema, {
				visits: [
					{
						product: {
							id: "9",
							minPrice: { currencyCode: "USD", units: BigInt(1) },
						},
					},
				],
			}),
		);
		await expect(fetchHistory()).rejects.toThrow(MoneyError);
	});

	it("refuses a max price in a currency it cannot show as TWD", async () => {
		client.listVisits.mockResolvedValue(
			create(ListVisitsResponseSchema, {
				visits: [
					{
						product: {
							id: "9",
							minPrice: twd(1),
							maxPrice: { currencyCode: "USD", units: BigInt(1) },
						},
					},
				],
			}),
		);
		await expect(fetchHistory()).rejects.toThrow(MoneyError);
	});
});
