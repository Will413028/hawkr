import { expect, type Page, test } from "@playwright/test";
import { OTHER_STORE } from "./helpers/fake-social-fixtures";
import {
	connectRequestMessage,
	couponMethod,
	couponPublicMethod,
	fulfillConnect,
	mockMyStore,
	seedStoredActiveRole,
	setupGatewayMocks,
} from "./helpers/mock-gateway";
import { gotoStreamed } from "./helpers/streamed-navigation";

const LOADER_KEY = "hawkr:initial-loader-seen";
const CAMPAIGN = {
	id: "0198c000-0000-7000-8000-000000000001",
	title: "開幕折價券",
	storeId: OTHER_STORE.id,
	cash: { amount: { currencyCode: "TWD", units: "50" } },
	thresholdAmount: { currencyCode: "TWD" },
	targetType: "TARGET_TYPE_ALL",
	endTime: "2027-12-31T00:00:00Z",
};

async function mockCoupons(page: Page): Promise<string[]> {
	const claims: string[] = [];
	await page.route(
		couponPublicMethod("ListClaimableCampaigns"),
		async (route) => {
			await fulfillConnect(route, {
				campaigns: [CAMPAIGN],
				nextPageToken: "",
			});
		},
	);
	await page.route(couponMethod("ClaimCoupon"), async (route) => {
		claims.push(String(connectRequestMessage(route).campaignId));
		await fulfillConnect(route, {
			voucher: {
				id: "0198c000-0000-7000-8000-000000000002",
				campaign: CAMPAIGN,
				status: "VOUCHER_STATUS_AVAILABLE",
			},
		});
	});
	return claims;
}

async function skipLoader(page: Page): Promise<void> {
	await page.addInitScript((key) => {
		sessionStorage.setItem(key, "1");
	}, LOADER_KEY);
}

test.describe("領取優惠券與切換買家身分", { tag: ["@ui"] }, () => {
	test.beforeEach(async ({ browserName: _browser }, testInfo) => {
		test.skip(
			testInfo.project.name !== "chromium",
			"The sidebar entry is a desktop layout; runs once in Chromium.",
		);
	});

	test("買家在賣家頁領券", async ({ page }) => {
		await setupGatewayMocks(page, {
			identity: { accountId: "42", roles: ["buyer"] },
			session: "identity",
		});
		const claims = await mockCoupons(page);
		await seedStoredActiveRole(page, "buyer");
		await skipLoader(page);

		await gotoStreamed(page, `/sellers/${OTHER_STORE.storeCode}/reviews`);
		const coupons = page.getByRole("region", { name: "可領取的優惠券" });
		await expect(coupons.getByText("開幕折價券")).toBeVisible();
		await coupons.getByRole("button", { name: "領取", exact: true }).click();

		await expect(
			coupons.getByRole("button", { name: "已領取", exact: true }),
		).toBeDisabled();
		await expect(
			coupons.getByText("已存到我的優惠券，結帳時可選用"),
		).toBeVisible();
		expect(claims).toEqual([CAMPAIGN.id]);
	});

	test("賣家切換成買家後逛商品並領券", async ({ page }) => {
		await setupGatewayMocks(page, {
			identity: { accountId: "43", roles: ["seller"] },
			session: "identity",
		});
		await mockMyStore(page, { id: "43", onboardingCompleted: true });
		const claims = await mockCoupons(page);
		await seedStoredActiveRole(page, "seller");
		await skipLoader(page);

		await gotoStreamed(page, `/sellers/${OTHER_STORE.storeCode}/reviews`);
		const coupons = page.getByRole("region", { name: "可領取的優惠券" });
		await coupons.getByRole("button", { name: "領取", exact: true }).click();

		const dialog = page.getByRole("dialog", { name: "切換到買家身分" });
		await expect(dialog).toBeVisible();
		expect(claims).toEqual([]);
		await dialog.getByRole("button", { name: "切換並繼續" }).click();

		await expect(
			coupons.getByRole("button", { name: "已領取", exact: true }),
		).toBeVisible();
		expect(claims).toEqual([CAMPAIGN.id]);
		await expect(page).toHaveURL(
			new RegExp(`/sellers/${OTHER_STORE.storeCode}/reviews$`),
		);
	});

	test("賣家中心的「前往賣場購物」切換身分並回首頁", async ({ page }) => {
		await setupGatewayMocks(page, {
			identity: { accountId: "43", roles: ["seller"] },
			session: "identity",
		});
		await mockMyStore(page, { id: "43", onboardingCompleted: true });
		await seedStoredActiveRole(page, "seller");
		await skipLoader(page);

		await page.goto("/seller-center/dashboard");
		await page
			.getByRole("complementary")
			.getByRole("button", { name: "前往賣場購物" })
			.click();

		await expect(page).toHaveURL(/\/(?:zh-TW)?$/);
		await expect(page).not.toHaveURL(/seller-center/);
	});
});
