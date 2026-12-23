import { expect, test } from "@playwright/test";
import {
	fulfillConnect,
	mockMyKyc,
	mockMyStore,
	orderingMethod,
	setupGatewayMocks,
} from "./helpers/mock-gateway";
import { gotoStreamed } from "./helpers/streamed-navigation";

const ORDER_NO = "HK-OWNER-01";

test("the owner sees the full recipient with no reveal step", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	const money = (units: string) => ({ currencyCode: "TWD", units });
	await setupGatewayMocks(page, {
		identity: { accountId: "200", roles: ["seller"] },
		session: "identity",
	});
	await mockMyStore(page, { id: "200", storeName: "收件資料測試商店" });
	await mockMyKyc(page, { status: "APPROVED" });
	await page.route(orderingMethod("GetSellerOrder"), (route) =>
		fulfillConnect(route, {
			order: {
				orderNo: ORDER_NO,
				status: "ORDER_STATUS_PAID",
				source: "ORDER_SOURCE_CATALOG",
				buyer: { buyerId: "300", displayName: "買家甲" },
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
				recipient: { name: "店主看得到", phone: "0912345678" },
				timeline: {
					placedAt: "2026-01-01T00:00:00Z",
					paidAt: "2026-01-01T00:00:00Z",
				},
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

	await expect(page.getByText("店主看得到")).toBeVisible();
	await expect(page.getByRole("link", { name: "電話聯絡" })).toHaveAttribute(
		"href",
		"tel:0912345678",
	);
	await expect(page.getByRole("button", { name: "傳送訊息" })).toBeVisible();
	await expect(page.getByRole("button", { name: "顯示收件資料" })).toHaveCount(
		0,
	);
});
