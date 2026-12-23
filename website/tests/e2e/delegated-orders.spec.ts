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
	orders: "fulfill" | "read",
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
