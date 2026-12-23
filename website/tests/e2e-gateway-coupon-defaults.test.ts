import assert from "node:assert/strict";
import test from "node:test";
import type { Page } from "@playwright/test";
import { setupGatewayMocks } from "./e2e/helpers/mock-gateway";

async function registeredUrls(
	roles: ReadonlyArray<"buyer" | "seller">,
): Promise<Array<string | RegExp>> {
	const patterns: Array<string | RegExp> = [];
	const page = {
		route: async (pattern: string | RegExp) => {
			patterns.push(pattern);
		},
		addInitScript: async () => {},
		context: () => ({
			addCookies: async () => {},
			addInitScript: async () => {},
			route: async (pattern: string | RegExp) => {
				patterns.push(pattern);
			},
		}),
	} as unknown as Page;
	await setupGatewayMocks(page, {
		identity: { accountId: "901", roles },
	});
	return patterns;
}

function covers(patterns: Array<string | RegExp>, url: string): boolean {
	return patterns.some((pattern) =>
		typeof pattern === "string" ? false : pattern.test(url),
	);
}

const COUPON = "/api/connect/hawkr.coupon.v1alpha1.CouponAppService";
const PUBLIC_COUPON = "/api/connect/hawkr.coupon.v1alpha1.CouponPublicService";

test("a buyer identity mocks the voucher reads the cart page issues", async () => {
	const patterns = await registeredUrls(["buyer"]);
	assert.ok(covers(patterns, `${COUPON}/ListMyVouchers?connect=v1`));
	assert.ok(
		covers(patterns, `${PUBLIC_COUPON}/ListClaimableCampaigns?connect=v1`),
	);
	assert.ok(!covers(patterns, `${COUPON}/ListCampaigns?connect=v1`));
});

test("a seller identity mocks the campaign list", async () => {
	const patterns = await registeredUrls(["seller"]);
	assert.ok(covers(patterns, `${COUPON}/ListCampaigns?connect=v1`));
	assert.ok(!covers(patterns, `${COUPON}/ListMyVouchers?connect=v1`));
});
