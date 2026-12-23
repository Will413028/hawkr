import { expect, type Page, test } from "@playwright/test";
import {
	connectRequestMessage,
	fulfillConnect,
	type MockStore,
	mockMyDashboard,
	mockMyKyc,
	mockMyStore,
	orderingMethod,
	setupGatewayMocks,
} from "./helpers/mock-gateway";

const SELLER_ID = "200";
const ACTIVE_ROLE_KEY = "hkui:auth:active-role";
const LOADER_KEY = "hawkr:initial-loader-seen";

const COMPLETED_COUNT = 27;

const ORDER_PAGE_SIZE = 20;

const SELLER_STORE: MockStore = {
	id: SELLER_ID,
	storeName: "數字對帳測試商店",
};

const COMPLETED_ORDERS = Array.from({ length: COMPLETED_COUNT }, (_, i) => {
	const orderNo = `HK-DONE-${String(i + 1).padStart(2, "0")}`;
	return {
		orderNo,
		status: "ORDER_STATUS_COMPLETED",
		buyer: { buyerId: "300", displayName: `對帳買家${i + 1}` },
		recipient: { name: `對帳收件人${i + 1}`, phone: "0912345678" },
		lines: [
			{
				id: `70${i}`,
				productId: "500",
				skuId: "1",
				productTitle: "對帳測試青菜",
				quantity: 1,
				unitPrice: { currencyCode: "TWD", units: "120" },
				lineTotal: { currencyCode: "TWD", units: "120" },
			},
		],
		payableAmount: { currencyCode: "TWD", units: "120" },
		placedAt: new Date(1767225600000 + i * 1000).toISOString(),
	};
});

async function prepareSellerOrdersPage(page: Page, baseURL: string) {
	await page.route("**/api/v1/**", (route) =>
		route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({ code: 0, data: {} }),
		}),
	);
	await setupGatewayMocks(page, {
		identity: {
			accountId: SELLER_ID,
			roles: ["seller"],
		},
		session: "identity",
	});
	await mockMyStore(page, SELLER_STORE);
	await mockMyKyc(page, { status: "APPROVED" });
	await mockMyDashboard(page, {
		orderStatusCounts: {
			pendingShipmentCount: 0,
			inProgressCount: 0,
			closedCount: COMPLETED_COUNT,
			aftersalesCount: 0,
		},
	});
	await page.route(orderingMethod("GetSellerOrderStatusCounts"), (route) =>
		fulfillConnect(route, { closed: String(COMPLETED_COUNT) }),
	);
	await page.route(orderingMethod("ListSellerOrders"), (route) => {
		const request = connectRequestMessage(route);
		const statuses = (request.statuses ?? []) as string[];
		if (!statuses.includes("ORDER_STATUS_COMPLETED")) {
			return fulfillConnect(route, { orders: [] });
		}
		return fulfillConnect(
			route,
			request.pageToken
				? { orders: COMPLETED_ORDERS.slice(ORDER_PAGE_SIZE) }
				: {
						orders: COMPLETED_ORDERS.slice(0, ORDER_PAGE_SIZE),
						nextPageToken: "page-2",
					},
		);
	});

	await page
		.context()
		.addCookies([{ name: "hk_session", value: "opaque", url: baseURL }]);
	await page.addInitScript(
		([roleKey, loaderKey]) => {
			localStorage.setItem(roleKey, "seller");
			sessionStorage.setItem(loaderKey, "1");
		},
		[ACTIVE_ROLE_KEY, LOADER_KEY] as const,
	);
}

function statCard(page: Page, label: string) {
	return page
		.locator(".seller-inventory__stats .seller-inventory__stat")
		.filter({ hasText: label })
		.first();
}

function visibleOrdersSurface(page: Page) {
	return page.locator(
		".seller-orders__desktop-view:visible, .seller-orders__mobile-view:visible",
	);
}

function orderRows(page: Page) {
	return visibleOrdersSurface(page).locator(
		".seller-orders__table--orders tbody tr, .seller-orders__mobile-list > li",
	);
}

function emptyOrdersState(page: Page) {
	return visibleOrdersSurface(page).getByText("目前沒有訂單", {
		exact: true,
	});
}

async function captureEvidence(page: Page, name: string) {
	const dir = process.env.EVIDENCE_DIR;
	if (!dir) return;
	await expect(page.locator(".initial-loader")).toHaveCount(0);
	await page.locator(".seller-inventory__stats").scrollIntoViewIfNeeded();
	await page.screenshot({ path: `${dir}/${name}.png` });
}

test.describe("賣家訂單管理：統計數字與清單的對帳", { tag: ["@ui"] }, () => {
	test("已完成 27／待出貨 0 時，預設 tab 是空的但已結束 tab 有 27 筆", async ({
		page,
		baseURL,
	}) => {
		test.skip(!baseURL, "baseURL is required");
		await prepareSellerOrdersPage(page, baseURL as string);

		await page.goto("/seller-center/orders");

		await expect(page.getByText(`共 ${COMPLETED_COUNT} 筆訂單`)).toBeVisible();
		await expect(statCard(page, "已結束")).toContainText(
			String(COMPLETED_COUNT),
		);
		await expect(statCard(page, "待出貨")).toContainText("0");

		await expect(emptyOrdersState(page)).toBeVisible();
		await captureEvidence(page, "377-item3-default-tab");

		await statCard(page, "已結束").click();
		await expect(orderRows(page)).toHaveCount(ORDER_PAGE_SIZE);
		await expect(
			visibleOrdersSurface(page).getByText("HK-DONE-01", { exact: true }),
		).toBeVisible();
		await captureEvidence(page, "377-item3-completed-tab");

		await visibleOrdersSurface(page)
			.getByRole("button", { name: "載入更多" })
			.click();
		await expect(orderRows(page)).toHaveCount(COMPLETED_COUNT);
		await expect(
			visibleOrdersSurface(page).getByText(`HK-DONE-${COMPLETED_COUNT}`, {
				exact: true,
			}),
		).toBeVisible();
	});
});
