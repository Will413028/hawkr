import { create } from "@bufbuild/protobuf";
import {
	ListMemberCardsResponseSchema,
	ListSpendingRecordsResponseSchema,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { beforeEach, describe, expect, it, vi } from "vitest";

const client = vi.hoisted(() => ({
	listMemberCards: vi.fn(),
	listSpendingRecords: vi.fn(),
}));
vi.mock("../connect/buyer", () => ({ buyerAppClient: () => client }));

import { fetchMemberCards, fetchSpendingRecords } from "./repo";

const twd = (units: number) => ({
	currencyCode: "TWD",
	units: BigInt(units),
});

describe("member cards repo", () => {
	beforeEach(() => vi.clearAllMocks());

	it("reads the card total from the Money amount", async () => {
		client.listMemberCards.mockResolvedValue(
			create(ListMemberCardsResponseSchema, {
				memberCards: [{ storeId: "3", totalSpent: twd(1280), vip: true }],
			}),
		);
		const page = await fetchMemberCards();
		expect(page.records[0]?.totalSpending).toBe("1280");
	});

	it("refuses a card total in a currency it cannot show as TWD", async () => {
		client.listMemberCards.mockResolvedValue(
			create(ListMemberCardsResponseSchema, {
				memberCards: [
					{
						storeId: "3",
						totalSpent: { currencyCode: "USD", units: BigInt(5) },
					},
				],
			}),
		);
		await expect(fetchMemberCards()).rejects.toThrow(MoneyError);
	});

	it("reads record amounts and totals from Money", async () => {
		client.listSpendingRecords.mockResolvedValue(
			create(ListSpendingRecordsResponseSchema, {
				records: [
					{
						orderNumber: "O1",
						amount: twd(120),
						refundedAmount: twd(20),
						couponApplied: true,
					},
				],
				totalSpent: twd(120),
				totalRefunded: twd(20),
			}),
		);
		const result = await fetchSpendingRecords({ sellerId: "3" });
		expect(result.records[0]).toMatchObject({ amount: "120", refund: "20" });
		expect(result.totalSpending).toBe("120");
		expect(result.totalRefund).toBe("20");
	});
});
