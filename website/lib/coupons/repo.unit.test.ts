import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	CampaignSchema,
	VoucherSchema,
	VoucherStatus,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { describe, expect, it, vi } from "vitest";
import { getCartCouponAvailability } from "@/lib/coupons/availability";

function twd(units: number) {
	return { currencyCode: "TWD", units: BigInt(units), nanos: 0 };
}

const mocks = vi.hoisted(() => ({
	getMyStore: vi.fn(),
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

vi.mock("../connect/seller", () => ({
	sellerAppClient: () => ({ getMyStore: mocks.getMyStore }),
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
						discount: { case: "cash", value: { amount: twd(100) } },
						thresholdAmount: twd(0),
						startTime: timestampFromDate(startsAt),
						endTime: timestampFromDate(expiresAt),
					}),
					status: VoucherStatus.AVAILABLE,
					estimatedDiscount: twd(100),
				}),
			],
			nextPageToken: "",
		});

		const { records } = await fetchAvailableCoupons({
			stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
			currency: "TWD",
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
						discount: { case: "cash", value: { amount: twd(50) } },
						thresholdAmount: twd(0),
					}),
					status: VoucherStatus.AVAILABLE,
					estimatedDiscount: twd(50),
				}),
			],
			nextPageToken: "",
		});

		const result = await fetchAvailableCoupons({
			stores: [{ storeId: "store-2", orderAmount: BigInt(500) }],
			currency: "TWD",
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
							discount: { case: "cash", value: { amount: twd(50) } },
							thresholdAmount: twd(0),
						}),
						status: VoucherStatus.AVAILABLE,
						estimatedDiscount: twd(50),
					}),
				],
				nextPageToken: "",
			});

		const result = await fetchAvailableCoupons({
			stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
			currency: "TWD",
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
			stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
			currency: "TWD",
		});

		expect(mocks.listMyVouchers).toHaveBeenCalledTimes(20);
	});

	it("sends the checkout order amount as Money in the cart currency", async () => {
		mocks.listMyVouchers
			.mockReset()
			.mockResolvedValue({ vouchers: [], nextPageToken: "" });

		await fetchAvailableCoupons({
			stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
			currency: "TWD",
		});

		expect(mocks.listMyVouchers.mock.calls[0]?.[0].checkout).toEqual({
			stores: [{ storeId: "store-1", orderAmount: twd(500) }],
		});
	});

	it("skips the checkout query when the cart currency is unknown", async () => {
		mocks.listMyVouchers.mockReset();

		const result = await fetchAvailableCoupons({
			stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
		});

		expect(result).toEqual({ records: [], total: 0 });
		expect(mocks.listMyVouchers).not.toHaveBeenCalled();
	});

	it("maps Money amounts back to the minor units used by the cart", async () => {
		mocks.listMyVouchers.mockReset().mockResolvedValue({
			vouchers: [
				create(VoucherSchema, {
					id: "voucher-3",
					campaign: create(CampaignSchema, {
						id: "campaign-3",
						discount: {
							case: "percent",
							value: { percent: 10, maxAmount: twd(80) },
						},
						thresholdAmount: twd(300),
					}),
					status: VoucherStatus.AVAILABLE,
					estimatedDiscount: twd(25),
				}),
				create(VoucherSchema, {
					id: "voucher-4",
					campaign: create(CampaignSchema, {
						id: "campaign-4",
						discount: { case: "cash", value: { amount: twd(60) } },
						thresholdAmount: twd(0),
					}),
					status: VoucherStatus.AVAILABLE,
				}),
			],
			nextPageToken: "",
		});

		const { records } = await fetchAvailableCoupons({
			stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
			currency: "TWD",
		});

		expect(records[0]).toMatchObject({
			maxDiscountAmount: 80,
			min_spend: 300,
			thresholdAmount: 300,
			thresholdAmountExact: BigInt(300),
			estimatedDiscount: BigInt(25),
		});
		expect(records[1]).toMatchObject({
			discountAmount: 60,
			discountAmountExact: BigInt(60),
			estimatedDiscount: BigInt(0),
			thresholdAmountExact: BigInt(0),
		});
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
		mocks.getMyStore.mockResolvedValue({ store: { currencyCode: "TWD" } });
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

	it("writes discount and threshold as Money in the store currency", async () => {
		vi.clearAllMocks();
		mocks.getMyStore.mockResolvedValue({ store: { currencyCode: "TWD" } });
		mocks.createCampaign.mockResolvedValue({ campaign: undefined });

		await createSellerCoupon({
			name: "回購券",
			type: "percent",
			value: 10,
			maxDiscountAmount: 80,
			starts_at: Date.parse("2026-06-18T18:00:00Z") / 1000,
			expires_at: Date.parse("2026-07-09T18:00:00Z") / 1000,
			targetType: "all",
			status: "active",
		});
		await createSellerCoupon({
			name: "現金券",
			type: "amount",
			value: 100,
			min_spend: 500,
			starts_at: Date.parse("2026-06-18T18:00:00Z") / 1000,
			expires_at: Date.parse("2026-07-09T18:00:00Z") / 1000,
			targetType: "all",
			status: "active",
		});

		const percent = mocks.createCampaign.mock.calls[0]?.[0].campaign;
		expect(percent.discount.value.maxAmount).toEqual(twd(80));
		expect(percent.thresholdAmount).toEqual(twd(0));
		const cash = mocks.createCampaign.mock.calls[1]?.[0].campaign;
		expect(cash.discount.value.amount).toEqual(twd(100));
		expect(cash.thresholdAmount).toEqual(twd(500));
	});

	it("refuses to create when the store currency is unknown", async () => {
		vi.clearAllMocks();
		mocks.getMyStore.mockResolvedValue({ store: { currencyCode: "" } });

		await expect(
			createSellerCoupon({
				name: "回購券",
				type: "amount",
				value: 100,
				starts_at: 1,
				expires_at: 2,
				targetType: "all",
				status: "active",
			}),
		).rejects.toThrow();
		expect(mocks.createCampaign).not.toHaveBeenCalled();
	});
});
