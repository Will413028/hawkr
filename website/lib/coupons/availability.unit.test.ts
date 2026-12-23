import { describe, expect, it } from "vitest";
import { getCartCouponAvailability } from "./availability";
import type { CartAvailableCoupon } from "./repo";

const context = {
	orderAmount: BigInt(800),
	storeAmounts: { "1": BigInt(600), "2": BigInt(200) },
};

function coupon(applicableStoreId?: string): CartAvailableCoupon {
	return {
		id: "v1",
		templateId: "c1",
		instanceId: "v1",
		name: "券",
		kind: "cash",
		hasStore: applicableStoreId !== undefined,
		applicableStoreId,
		estimatedDiscount: BigInt(50),
		thresholdAmountExact: BigInt(500),
	} as CartAvailableCoupon;
}

describe("coupon availability across several stores", () => {
	it("measures a platform coupon against the whole selection", () => {
		expect(getCartCouponAvailability(coupon(), context).usable).toBe(true);
	});

	it("measures a store coupon against that store only", () => {
		expect(getCartCouponAvailability(coupon("2"), context)).toEqual({
			usable: false,
			reason: "再購買 NT$ 300 即可使用",
		});
		expect(getCartCouponAvailability(coupon("1"), context).usable).toBe(true);
		expect(getCartCouponAvailability(coupon("3"), context).reason).toBe(
			"本次訂單不適用",
		);
	});
});
