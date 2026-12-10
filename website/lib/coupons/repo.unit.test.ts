import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	CampaignSchema,
	VoucherSchema,
	VoucherStatus,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { describe, expect, it, vi } from "vitest";
import { getCartCouponAvailability } from "@/features/cart/couponAvailability";

const mocks = vi.hoisted(() => ({
	claimCoupon: vi.fn(),
	listMyVouchers: vi.fn(),
	createCampaign: vi.fn(),
}));

vi.mock("../connect/coupon", () => ({
	couponAppClient: () => ({
		claimCoupon: mocks.claimCoupon,
		listMyVouchers: mocks.listMyVouchers,
		createCampaign: mocks.createCampaign,
	}),
}));

import { createSellerCoupon } from "../seller/repo";
import { claimCoupon, fetchAvailableCoupons, fetchMyCoupons } from "./repo";

describe("claimCoupon", () => {
	it("sends the selected campaign id", async () => {
		mocks.claimCoupon.mockResolvedValue({ voucher: { id: "voucher-1" } });

		await expect(claimCoupon("campaign-1")).resolves.toBe(true);
		expect(mocks.claimCoupon).toHaveBeenCalledWith({
			campaignId: "campaign-1",
		});
	});
});

describe("fetchAvailableCoupons", () => {
	it("maps protobuf timestamps to milliseconds used by cart availability", async () => {
		const startsAt = new Date("2026-07-10T00:00:00.000Z");
		const expiresAt = new Date("2026-07-12T00:00:00.000Z");
		mocks.listMyVouchers.mockResolvedValue({
			vouchers: [
				create(VoucherSchema, {
					id: "voucher-1",
					campaign: create(CampaignSchema, {
						id: "campaign-1",
						title: "Coupon",
						discount: { case: "cash", value: { amount: BigInt(100) } },
						startTime: timestampFromDate(startsAt),
						endTime: timestampFromDate(expiresAt),
					}),
					status: VoucherStatus.AVAILABLE,
					estimatedDiscount: BigInt(100),
				}),
			],
			nextPageToken: "",
		});

		const { records } = await fetchAvailableCoupons({
			storeId: "store-1",
			orderAmount: BigInt(500),
		});
		const coupon = records[0];

		expect(coupon).toBeDefined();
		if (!coupon) return;
		expect(coupon.starts_at).toBe(startsAt.getTime());
		expect(coupon.expires_at).toBe(expiresAt.getTime());
		expect(
			getCartCouponAvailability(coupon, {
				orderAmount: BigInt(500),
				now: Date.parse("2026-07-11T00:00:00.000Z"),
			}),
		).toEqual({ usable: true, reason: null });
	});

	it("uses storeId as scope when the optional store card is missing", async () => {
		mocks.listMyVouchers.mockReset().mockResolvedValue({
			vouchers: [
				create(VoucherSchema, {
					id: "voucher-1",
					campaign: create(CampaignSchema, {
						id: "campaign-1",
						storeId: "store-2",
						discount: { case: "cash", value: { amount: BigInt(50) } },
					}),
					status: VoucherStatus.AVAILABLE,
					estimatedDiscount: BigInt(50),
				}),
			],
			nextPageToken: "",
		});

		const result = await fetchAvailableCoupons({
			storeId: "store-2",
			orderAmount: BigInt(500),
		});

		expect(result.records[0]?.hasStore).toBe(true);
		expect(result.records[0]?.applicableStoreId).toBe("store-2");
		expect(result.records[0]?.sellerName).toBeUndefined();
	});

	it("follows checkout voucher pages to keep later coupons available", async () => {
		vi.clearAllMocks();
		mocks.listMyVouchers
			.mockResolvedValueOnce({ vouchers: [], nextPageToken: "page-2" })
			.mockResolvedValueOnce({
				vouchers: [
					create(VoucherSchema, {
						id: "voucher-2",
						campaign: create(CampaignSchema, {
							id: "campaign-2",
							discount: { case: "cash", value: { amount: BigInt(50) } },
						}),
						status: VoucherStatus.AVAILABLE,
						estimatedDiscount: BigInt(50),
					}),
				],
				nextPageToken: "",
			});

		const result = await fetchAvailableCoupons({
			storeId: "store-1",
			orderAmount: BigInt(500),
			pageSize: 1,
		});

		expect(mocks.listMyVouchers).toHaveBeenCalledTimes(2);
		expect(mocks.listMyVouchers.mock.calls[1]?.[0].pageToken).toBe("page-2");
		expect(result.records.map((coupon) => coupon.instanceId)).toEqual([
			"voucher-2",
		]);
	});

	it("caps checkout voucher pagination at twenty pages", async () => {
		let pagesServed = 0;
		mocks.listMyVouchers.mockReset().mockImplementation(async () => {
			pagesServed += 1;
			return {
				vouchers: [],
				nextPageToken: pagesServed <= 21 ? `page-${pagesServed}` : "",
			};
		});

		await fetchAvailableCoupons({
			storeId: "store-1",
			orderAmount: BigInt(500),
		});

		expect(mocks.listMyVouchers).toHaveBeenCalledTimes(20);
	});

	it("fetchMyCoupons stays on a single page", async () => {
		mocks.listMyVouchers
			.mockReset()
			.mockResolvedValueOnce({ vouchers: [], nextPageToken: "page-2" })
			.mockResolvedValueOnce({ vouchers: [], nextPageToken: "" });

		await fetchMyCoupons({ status: "unused" });

		expect(mocks.listMyVouchers).toHaveBeenCalledTimes(1);
	});
});

describe("createSellerCoupon", () => {
	it("uses Taipei calendar day boundaries for campaign timestamps", async () => {
		vi.clearAllMocks();
		mocks.createCampaign.mockResolvedValue({ campaign: undefined });

		await createSellerCoupon({
			name: "回購券",
			type: "amount",
			value: 100,
			starts_at: Date.parse("2026-06-18T18:00:00Z") / 1000,
			expires_at: Date.parse("2026-07-09T18:00:00Z") / 1000,
			targetType: "all",
			status: "active",
		});

		const request = mocks.createCampaign.mock.calls[0]?.[0];
		expect(new Date(Number(request.campaign.startTime.seconds) * 1000)).toEqual(
			new Date("2026-06-18T16:00:00Z"),
		);
		expect(new Date(Number(request.campaign.endTime.seconds) * 1000)).toEqual(
			new Date("2026-07-10T15:59:59Z"),
		);
	});
});
