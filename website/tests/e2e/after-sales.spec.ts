import { expect, type Page, test } from "@playwright/test";
import {
	connectRequestMessage,
	fulfillConnect,
	mockMyKyc,
	mockMyStore,
	orderingMethod,
	setupGatewayMocks,
} from "./helpers/mock-gateway";
import { gotoStreamed } from "./helpers/streamed-navigation";

const ORDER_NO = "HK-AFTER-01";
const AFTER_SALE_ID = "9001";
const FUTURE = "2099-01-01T00:00:00Z";
const PNG = Buffer.from(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
	"base64",
);

const money = (units: string) => ({ currencyCode: "TWD", units });

const lines = [
	{
		id: "701",
		productId: "500",
		skuId: "1",
		productTitle: "測試青菜",
		quantity: 1,
		unitPrice: money("120"),
		lineTotal: money("120"),
	},
];

const amounts = {
	itemsSubtotal: money("120"),
	shippingFee: money("0"),
	discountAmount: money("0"),
	payableAmount: money("120"),
};

const returnAddress = {
	receiverName: "退貨收件人",
	receiverPhone: "0912345678",
	address: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000050",
		addressLines: ["測試路1號"],
	},
};

async function signIn(
	page: Page,
	baseURL: string | undefined,
	role: "buyer" | "seller",
) {
	await setupGatewayMocks(page, {
		identity: {
			accountId: "200",
			roles: role === "seller" ? ["seller"] : ["buyer"],
		},
		session: "identity",
	});
	await page
		.context()
		.addCookies([{ name: "hk_session", value: "opaque", url: baseURL }]);
	await page.addInitScript((activeRole) => {
		localStorage.setItem("hkui:auth:active-role", activeRole);
		sessionStorage.setItem("hawkr:initial-loader-seen", "1");
	}, role);
}

test("a buyer requests a return and reports the shipment back", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await signIn(page, baseURL, "buyer");
	const requests: Record<string, Record<string, unknown>> = {};
	const afterSale = {
		id: AFTER_SALE_ID,
		orderNo: ORDER_NO,
		type: "AFTER_SALE_TYPE_RETURN",
		createdAt: "2026-01-01T00:00:00Z",
		returnRequest: {
			status: "RETURN_REQUEST_STATUS_APPROVED",
			reason: "RETURN_REASON_DEFECTIVE",
			respondDueAt: "2026-01-04T00:00:00Z",
			shipBackDueAt: FUTURE,
			returnAddress,
			shippingPayer: "RETURN_SHIPPING_PAYER_SELLER",
		},
	};
	await page.route(orderingMethod("GetOrder"), (route) =>
		fulfillConnect(route, {
			order: {
				orderNo: ORDER_NO,
				status: "ORDER_STATUS_SHIPPED",
				source: "ORDER_SOURCE_CATALOG",
				store: {
					id: "300",
					name: "測試商店",
					status: "STORE_CARD_STATUS_OPEN",
				},
				lines,
				amounts,
				timeline: { placedAt: "2026-01-01T00:00:00Z" },
			},
		}),
	);
	await page.route(orderingMethod("CreateReturnRequest"), (route) => {
		requests.create = connectRequestMessage(route);
		return fulfillConnect(route, { afterSale });
	});
	await page.route(orderingMethod("GetAfterSale"), (route) =>
		fulfillConnect(route, { afterSale }),
	);
	await page.route(orderingMethod("ShipReturn"), (route) => {
		requests.ship = connectRequestMessage(route);
		return fulfillConnect(route, { afterSale });
	});

	await gotoStreamed(page, `/account/orders/${ORDER_NO}`);
	await page.getByRole("link", { name: "有問題？" }).click();
	await page.getByRole("button", { name: /^退貨原因/ }).click();
	await page.getByRole("option", { name: "商品有瑕疵或損壞" }).click();
	await page.getByRole("button", { name: "送出申請" }).click();

	await expect(page).toHaveURL(
		new RegExp(`/account/after-sales/${AFTER_SALE_ID}`),
	);
	expect(requests.create).toMatchObject({
		orderNo: ORDER_NO,
		reason: "RETURN_REASON_DEFECTIVE",
	});

	await page.getByRole("button", { name: /^物流公司/ }).click();
	await page.getByRole("option", { name: "黑貓宅急便" }).click();
	await page.getByLabel("追蹤號碼").fill("TRACK-1");
	await page.getByRole("button", { name: "我已寄出" }).click();

	await expect
		.poll(() => requests.ship)
		.toMatchObject({
			returnRequestId: AFTER_SALE_ID,
			carrier: "CARRIER_BLACK_CAT",
			trackingNo: "TRACK-1",
		});
});

test("a seller refunds part of a returned order with a reason and a private photo", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await signIn(page, baseURL, "seller");
	await mockMyStore(page, { id: "200", storeName: "售後測試商店" });
	await mockMyKyc(page, { status: "APPROVED" });
	let confirmed: Record<string, unknown> | undefined;
	const afterSale = {
		id: AFTER_SALE_ID,
		orderNo: ORDER_NO,
		type: "AFTER_SALE_TYPE_RETURN",
		createdAt: "2026-01-01T00:00:00Z",
		returnRequest: {
			status: "RETURN_REQUEST_STATUS_SHIPPED_BACK",
			reason: "RETURN_REASON_DEFECTIVE",
			respondDueAt: "2026-01-04T00:00:00Z",
			returnAddress,
			returnCarrier: "CARRIER_BLACK_CAT",
			returnTrackingNo: "TRACK-1",
			shippedBackAt: "2026-01-05T00:00:00Z",
			confirmDueAt: FUTURE,
		},
	};
	await page.route(orderingMethod("GetSellerOrder"), (route) =>
		fulfillConnect(route, {
			order: {
				orderNo: ORDER_NO,
				status: "ORDER_STATUS_SHIPPED",
				source: "ORDER_SOURCE_CATALOG",
				buyer: { buyerId: "300", displayName: "買家甲" },
				lines,
				amounts,
				timeline: { placedAt: "2026-01-01T00:00:00Z" },
				afterSales: [afterSale],
			},
		}),
	);
	await page.route(
		/\/api\/connect\/hawkr\.media\.v1alpha1\.MediaAppService\/BeginSecureUpload(?:\?|$)/,
		(route) =>
			fulfillConnect(route, {
				stagedToken: "staged-1",
				chunkSize: 10485760,
				chunkCount: 1,
			}),
	);
	await page.route(
		/\/api\/files\/secure_uploads\/staged-1\/chunks\/0$/,
		(route) => route.fulfill({ status: 200, body: "" }),
	);
	await page.route(orderingMethod("ConfirmReturnReceipt"), (route) => {
		confirmed = connectRequestMessage(route);
		return fulfillConnect(route, { afterSale });
	});

	await gotoStreamed(page, `/seller-center/orders/${ORDER_NO}`);
	await page.getByRole("button", { name: "確認收到" }).click();
	const dialog = page.getByRole("dialog", { name: "確認收到並退款" });
	await dialog.getByRole("radio", { name: "部分" }).check();
	await dialog
		.getByLabel(/^退款金額/)
		.last()
		.fill("60");
	await dialog.getByLabel(/^扣款原因/).fill("包裝拆封");
	await dialog.locator('input[type="file"]').setInputFiles({
		name: "inspection.png",
		mimeType: "image/png",
		buffer: PNG,
	});
	await page.getByRole("button", { name: /^(確認上傳|完成)$/ }).click();
	await expect(dialog.getByRole("img", { name: /已上傳照片 1/ })).toBeVisible();
	await dialog.getByRole("button", { name: "確認並退款" }).click();
	expect(confirmed).toBeUndefined();
	await expect(dialog.getByRole("status")).toContainText("無法復原");
	await dialog.getByRole("button", { name: "確認並退款" }).click();

	await expect
		.poll(() => confirmed)
		.toMatchObject({
			returnRequestId: AFTER_SALE_ID,
			refundAmount: { currencyCode: "TWD", units: "60" },
			shortRefundReason: "包裝拆封",
			evidenceStagedTokens: ["staged-1"],
		});
});
