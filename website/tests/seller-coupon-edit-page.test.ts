import assert from "node:assert/strict";
import test, { mock } from "node:test";

mock.module("@/features/seller-center/coupons/CouponFormClient", {
	defaultExport: () => null,
});

test("the coupon edit page edits the coupon named in the URL", async () => {
	const { default: Page } = await import(
		"../app/[locale]/(seller)/seller-center/coupons/[id]/edit/page"
	);
	const id = "0192a000-0000-7000-8000-000000000900";
	const element = await Page({ params: Promise.resolve({ id }) });
	assert.deepEqual(element.props, { mode: "edit", couponId: id });
});
