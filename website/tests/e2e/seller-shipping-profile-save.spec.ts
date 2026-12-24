import { expect, test } from "@playwright/test";
import {
	CREATE_MY_SHIPPING_PROFILE_URL,
	connectRequestMessage,
	fulfillConnect,
	LIST_MY_SHIPPING_OPTIONS_URL,
	LIST_MY_SHIPPING_PROFILES_URL,
	LIST_SHIPPING_ZONE_TEMPLATES_URL,
	type MockStore,
	mockMyKyc,
	mockMyStore,
	setupGatewayMocks,
} from "./helpers/mock-gateway";

const SELLER_ID = "200";
const STORE: MockStore = { id: SELLER_ID, storeName: "運送設定測試商店" };

test.describe("seller shipping profile create", { tag: ["@ui"] }, () => {
	test("first profile is saved as the default with Taiwan as the destination", async ({
		page,
		baseURL,
	}) => {
		test.skip(!baseURL, "Playwright baseURL is required");

		await page.route("**/api/connect/**", (route) => {
			void fulfillConnect(route, {});
		});
		await setupGatewayMocks(page, {
			identity: { accountId: SELLER_ID, roles: ["seller"] },
			session: "identity",
		});
		await mockMyStore(page, STORE);
		await mockMyKyc(page, { status: "APPROVED" });
		await page.route(LIST_MY_SHIPPING_PROFILES_URL, (route) => {
			void fulfillConnect(route, { profiles: [] });
		});
		await page.route(LIST_MY_SHIPPING_OPTIONS_URL, (route) => {
			void fulfillConnect(route, {
				options: [{ optionId: "1", name: "標準運費", etag: "1", zoneCount: 0 }],
			});
		});
		await page.route(LIST_SHIPPING_ZONE_TEMPLATES_URL, (route) => {
			void fulfillConnect(route, {
				templates: [],
				enabledRegionCodes: ["TW"],
			});
		});
		const saved: Record<string, unknown>[] = [];
		await page.route(CREATE_MY_SHIPPING_PROFILE_URL, (route) => {
			const profile = connectRequestMessage(route).profile as Record<
				string,
				unknown
			>;
			saved.push(profile);
			void fulfillConnect(route, {
				profile: { ...profile, profileId: "1", etag: "1" },
			});
		});

		await page.goto(`${baseURL}/seller-center/me/shipping/new`);
		await page.getByLabel("設定檔名稱").fill("標準運送");
		await page.getByRole("button", { name: "編輯" }).click();
		await page.getByLabel("運費", { exact: true }).fill("60");
		await page.getByRole("button", { name: "完成" }).click();
		await page.getByRole("button", { name: "儲存", exact: true }).click();

		await expect.poll(() => saved.length).toBe(1);
		const profile = saved[0] as {
			name: string;
			isDefault: boolean;
			handlingDays: number;
			zones: {
				members: { regionCode: string }[];
				rates: {
					optionId: string;
					amount: { currencyCode: string; units: string };
					transitDaysMin: number;
					transitDaysMax: number;
				}[];
			}[];
		};
		expect(profile.name).toBe("標準運送");
		expect(profile.isDefault).toBe(true);
		expect(profile.zones[0]?.members[0]?.regionCode).toBe("TW");
		expect(profile.handlingDays).toBe(3);
		expect(profile.zones[0]?.rates).toHaveLength(1);
		expect(profile.zones[0]?.rates[0]).toMatchObject({
			optionId: "1",
			amount: { currencyCode: "TWD", units: "60" },
			transitDaysMin: 1,
			transitDaysMax: 3,
		});
	});
});
