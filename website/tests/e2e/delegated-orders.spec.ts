import { expect, type Page, test } from "@playwright/test";
import {
	delegatedStoreFixture,
	E2E_ADMIN_TOKEN,
} from "./helpers/fake-delegation-upstream";
import {
	FAKE_ORDER_NO,
	MASKED_NAME,
	REVEALED_NAME,
	REVEALED_NOTE,
	REVEALED_PHONE,
} from "./helpers/fake-order-book";
import { gotoStreamed } from "./helpers/streamed-navigation";
import { workspaceBaseUrl } from "./helpers/workspace-origin";

test.use({
	extraHTTPHeaders: { "cf-access-jwt-assertion": E2E_ADMIN_TOKEN },
});

async function open(
	page: Page,
	baseURL: string | undefined,
	path: string,
	orders: NonNullable<Parameters<typeof delegatedStoreFixture>[0]>["orders"],
) {
	const store = delegatedStoreFixture({ orders });
	await gotoStreamed(
		page,
		`${workspaceBaseUrl(baseURL)}/adm/${store.sessionId}/${path}`,
	);
	return store;
}

function methodCalls(page: Page) {
	const calls: string[] = [];
	page.on("request", (request) => {
		const url = new URL(request.url());
		if (url.pathname.includes("Service/"))
			calls.push(url.pathname.split("/").at(-1) ?? "");
	});
	return calls;
}

test("a delegate goes from the list to the detail, reveals and ships", {
	tag: ["@ui"],
}, async ({ page, baseURL, isMobile }) => {
	test.skip(isMobile, "the phone layout keeps orders in a disclosure");
	const calls = methodCalls(page);
	await open(page, baseURL, "orders", "fulfill");
	await page.getByRole("button", { name: /^權限 \d+ 項$/ }).click();
	const permissions = page.getByRole("dialog", { name: "本次代行的權限" });
	await expect(
		permissions.getByText("查看訂單", { exact: true }),
	).toBeVisible();
	await expect(permissions.getByText("出貨", { exact: true })).toBeVisible();
	await page.keyboard.press("Escape");
	await expect(permissions).toHaveCount(0);
	const table = page.getByRole("table");
	await expect(table.getByText(FAKE_ORDER_NO)).toBeVisible();
	await expect(page.getByRole("button", { name: "匯出" })).toHaveCount(0);
	await expect(table.getByRole("link", { name: "買家甲" })).toHaveCount(0);
	await table.getByRole("button", { name: "查看詳情", exact: true }).click();

	const drawer = page.getByRole("dialog").filter({ hasText: "訂單詳情" });
	await expect(drawer.getByText(MASKED_NAME)).toBeVisible();
	await expect(drawer.getByRole("link", { name: "電話聯絡" })).toHaveCount(0);
	await expect(
		drawer.getByRole("button", { name: "複製", exact: true }),
	).toHaveCount(0);
	await expect(drawer.getByRole("button", { name: "傳送訊息" })).toHaveCount(0);
	await drawer.getByRole("button", { name: "顯示收件資料" }).click();
	await expect(drawer.getByText(REVEALED_NAME)).toBeVisible();
	await expect(drawer.getByText(REVEALED_NOTE)).toBeVisible();
	await expect(drawer.getByRole("link", { name: "電話聯絡" })).toHaveAttribute(
		"href",
		`tel:${REVEALED_PHONE}`,
	);

	await drawer.getByRole("button", { name: "填寫出貨資訊" }).click();
	await page.getByLabel("追蹤號碼").fill("E2E-TRACK-1");
	await page.getByRole("button", { name: "確認出貨" }).click();
	await expect(drawer.getByText("已出貨").first()).toBeVisible();
	await expect(
		drawer.getByRole("button", { name: "填寫出貨資訊" }),
	).toHaveCount(0);
	expect(calls).not.toContain("GetMyOrderEarnings");
	expect(calls).not.toContain("GetMyStore");
});

test("a delegate without the fulfil capability cannot ship or cancel", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await open(page, baseURL, `orders/${FAKE_ORDER_NO}`, "read");
	await expect(page.getByText(MASKED_NAME)).toBeVisible();
	await expect(
		page.getByRole("button", { name: "顯示收件資料" }),
	).toBeVisible();
	for (const name of ["填寫出貨資訊", "取消訂單", "傳送訊息"])
		await expect(page.getByRole("button", { name })).toHaveCount(0);
});

test("a delegate with the refund capability cancels and sees what is refunded", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await open(page, baseURL, `orders/${FAKE_ORDER_NO}`, "refund");
	await expect(page.getByRole("button", { name: "填寫出貨資訊" })).toHaveCount(
		0,
	);
	await page.getByRole("button", { name: "取消訂單" }).click();
	const dialog = page.getByRole("dialog", { name: "取消這筆訂單？" });
	await expect(dialog.getByText("退款金額：NT$ 660")).toBeVisible();
	await expect(
		dialog.getByText("以店家名義執行，並記錄你的身分。"),
	).toBeVisible();
	await dialog.getByLabel("取消原因（買家看得到）").fill("店家來電要求取消");
	const sent = page.waitForRequest((request) =>
		request.url().endsWith("/CancelSellerOrder"),
	);
	await dialog.getByRole("button", { name: "取消訂單" }).click();
	expect((await sent).postDataJSON()).toMatchObject({
		orderNo: FAKE_ORDER_NO,
		remark: "店家來電要求取消",
		requestId: expect.stringMatching(/^[0-9a-f-]{36}$/),
	});
	await expect(page.getByRole("button", { name: "取消訂單" })).toHaveCount(0);
});

const AFTER_SALE_DECISIONS = [
	"同意退貨",
	"拒絕",
	"免寄回直接退款",
	"確認收到",
	"同意全額退款",
];

test("a delegate with the refund capability refunds part of a shipped order", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await open(page, baseURL, `orders/${FAKE_ORDER_NO}`, "shipped-refund");
	await page.getByRole("button", { name: "退款給買家", exact: true }).click();
	const dialog = page.getByRole("dialog", { name: "退款給買家" });
	await expect(
		dialog.getByText("以店家名義執行，並記錄你的身分。"),
	).toBeVisible();
	await dialog.getByRole("radio", { name: "部分", exact: true }).check();
	const amount = dialog.getByRole("textbox", { name: /NT\$ 660/ });
	await amount.fill("100");
	await dialog.getByLabel("退款原因（買家看得到）").fill("店家來電要求退款");
	const sent = page.waitForRequest((request) =>
		request.url().endsWith("/RefundSellerOrder"),
	);
	await dialog.getByRole("button", { name: "確認退款" }).click();
	expect((await sent).postDataJSON()).toMatchObject({
		orderNo: FAKE_ORDER_NO,
		amount: { currencyCode: "TWD", units: "100" },
		reason: "店家來電要求退款",
		requestId: expect.stringMatching(/^[0-9a-f-]{36}$/),
	});
	await expect(dialog).toHaveCount(0);
	await expect(page.getByText("店家來電要求退款")).toBeVisible();
});

test("a delegate without the refund capability has no refund button", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	await open(page, baseURL, `orders/${FAKE_ORDER_NO}`, "shipped-fulfill");
	await expect(page.getByText(MASKED_NAME)).toBeVisible();
	await expect(
		page.getByRole("button", { name: "退款給買家", exact: true }),
	).toHaveCount(0);
});

for (const orders of ["return-refund", "return-fulfill"] as const) {
	test(`after-sale decisions stay hidden from a delegate: ${orders}`, {
		tag: ["@ui"],
	}, async ({ page, baseURL }) => {
		await open(page, baseURL, `orders/${FAKE_ORDER_NO}`, orders);
		await expect(page.getByText(/退貨申請（請在/).first()).toBeVisible();
		for (const name of [...AFTER_SALE_DECISIONS, "退款給買家"])
			await expect(page.getByRole("button", { name, exact: true })).toHaveCount(
				0,
			);
	});
}
