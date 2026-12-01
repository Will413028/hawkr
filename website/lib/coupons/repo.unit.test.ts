import { describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ claimCoupon: vi.fn() }));

vi.mock("../connect/coupon", () => ({
	couponAppClient: () => ({ claimCoupon: mocks.claimCoupon }),
}));

import { claimCoupon } from "./repo";

describe("claimCoupon", () => {
	it("sends the selected campaign id", async () => {
		mocks.claimCoupon.mockResolvedValue({ voucher: { id: "voucher-1" } });

		await expect(claimCoupon("campaign-1")).resolves.toBe(true);
		expect(mocks.claimCoupon).toHaveBeenCalledWith({
			campaignId: "campaign-1",
		});
	});
});
