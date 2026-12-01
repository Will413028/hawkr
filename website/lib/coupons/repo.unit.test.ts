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
}));

vi.mock("../connect/coupon", () => ({
	couponAppClient: () => ({
		claimCoupon: mocks.claimCoupon,
		listMyVouchers: mocks.listMyVouchers,
	}),
}));

import { claimCoupon, fetchAvailableCoupons } from "./repo";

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
			orderAmount: 500,
		});
		const coupon = records[0];

		expect(coupon).toBeDefined();
		if (!coupon) return;
		expect(coupon.starts_at).toBe(startsAt.getTime());
		expect(coupon.expires_at).toBe(expiresAt.getTime());
		expect(
			getCartCouponAvailability(coupon, {
				orderAmount: 500,
				shippingFee: 0,
				now: Date.parse("2026-07-11T00:00:00.000Z"),
			}),
		).toEqual({ usable: true, reason: null });
	});
});
