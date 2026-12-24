import { expect, test } from "@playwright/test";
import {
	fulfillConnect,
	mockMyKyc,
	mockMyStore,
	orderingMethod,
	setupGatewayMocks,
} from "./helpers/mock-gateway";
import { gotoStreamed } from "./helpers/streamed-navigation";

const ORDER_NO = "HK-CLEARED-01";
const REMOVED = "收件資料已超過保存期限，已清除。";

const money = (units: string) => ({ currencyCode: "TWD", units });
const order = {
	orderNo: ORDER_NO,
	status: "ORDER_STATUS_COMPLETED",
	source: "ORDER_SOURCE_CATALOG",
	lines: [
		{
			id: "701",
			productId: "500",
			skuId: "1",
			productTitle: "測試青菜",
			quantity: 1,
			unitPrice: money("120"),
			lineTotal: money("120"),
		},
	],
	amounts: {
		itemsSubtotal: money("120"),
		shippingFee: money("0"),
		discountAmount: money("0"),
		payableAmount: money("120"),
	},
	recipient: {
		address: {
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000030",
		},
	},
	shipments: [{ carrier: "CARRIER_BLACK_CAT", trackingNo: "TRACK-CLEARED" }],
	timeline: {
		placedAt: "2026-01-01T00:00:00Z",
		paidAt: "2026-01-01T00:00:00Z",
		completedAt: "2026-01-10T00:00:00Z",
	},
	personalDataClearedAt: "2026-07-09T00:00:00Z",
};

test("a buyer sees that the recipient details were removed", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await setupGatewayMocks(page, {
		identity: { accountId: "200", roles: ["buyer"] },
		session: "identity",
	});
	await page.route(orderingMethod("GetOrder"), (route) =>
		fulfillConnect(route, {
			order: {
				...order,
				store: {
					id: "300",
					name: "測試商店",
					status: "STORE_CARD_STATUS_OPEN",
				},
			},
		}),
	);
	await page
		.context()
		.addCookies([{ name: "hk_session", value: "opaque", url: baseURL }]);
	await page.addInitScript(() => {
		localStorage.setItem("hkui:auth:active-role", "buyer");
		sessionStorage.setItem("hawkr:initial-loader-seen", "1");
	});

	await gotoStreamed(page, `/account/orders/${ORDER_NO}`);

	await expect(page.getByText(REMOVED)).toBeVisible();
	await expect(page.getByText("臺北市大安區")).toBeVisible();
	await expect(page.getByText("TRACK-CLEARED")).toBeVisible();
	await expect(page.getByText("收件人", { exact: true })).toHaveCount(0);
	await expect(page.getByText("電話", { exact: true })).toHaveCount(0);
});

test("a seller sees that the recipient details were removed", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await setupGatewayMocks(page, {
		identity: { accountId: "200", roles: ["seller"] },
		session: "identity",
	});
	await mockMyStore(page, { id: "200", storeName: "收件資料測試商店" });
	await mockMyKyc(page, { status: "APPROVED" });
	await page.route(orderingMethod("GetSellerOrder"), (route) =>
		fulfillConnect(route, {
			order: {
				...order,
				buyer: { buyerId: "300", displayName: "買家甲" },
			},
		}),
	);
	await page
		.context()
		.addCookies([{ name: "hk_session", value: "opaque", url: baseURL }]);
	await page.addInitScript(() => {
		localStorage.setItem("hkui:auth:active-role", "seller");
		sessionStorage.setItem("hawkr:initial-loader-seen", "1");
	});

	await gotoStreamed(page, `/seller-center/orders/${ORDER_NO}`);

	await expect(page.getByText(REMOVED)).toBeVisible();
	await expect(page.getByText("臺北市大安區")).toBeVisible();
	await expect(page.getByText("收件人", { exact: true })).toHaveCount(0);
	await expect(page.getByRole("link", { name: "電話聯絡" })).toHaveCount(0);
	await expect(page.getByRole("button", { name: "顯示收件資料" })).toHaveCount(
		0,
	);
});
