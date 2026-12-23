import { expect, test } from "@playwright/test";
import { SESSION_COOKIE_NAME } from "../../lib/auth/session-cookie";
import {
	delegatedStoreFixture,
	E2E_ADMIN_TOKEN,
} from "./helpers/fake-delegation-upstream";
import { gotoStreamed } from "./helpers/streamed-navigation";
import { workspaceBaseUrl } from "./helpers/workspace-origin";

const OWNER_LINE = "聯絡人姓名、手機與客服電子信箱由店主維護，代行時不顯示。";

test.use({
	extraHTTPHeaders: { "cf-access-jwt-assertion": E2E_ADMIN_TOKEN },
});

test("a delegate without an owner login saves the store and refreshes the public page", {
	tag: ["@ui"],
}, async ({ page, context, baseURL }) => {
	const store = delegatedStoreFixture();
	const publicPage = `${baseURL}/sellers/${store.storeCode}/reviews`;
	const publicHtml = async () => (await page.request.get(publicPage)).text();
	expect(await publicHtml()).toContain(store.storeName);
	expect((await context.cookies()).map((cookie) => cookie.name)).not.toContain(
		SESSION_COOKIE_NAME,
	);

	await gotoStreamed(
		page,
		`${workspaceBaseUrl(baseURL)}/adm/${store.sessionId}/storefront`,
	);
	const name = page.getByLabel("商店名稱");
	await expect(name).toHaveValue(store.storeName);
	await expect(page.getByText(OWNER_LINE)).toBeVisible();
	for (const label of ["聯絡人姓名", "聯絡人手機", "客服電子信箱"])
		await expect(page.getByLabel(label, { exact: true })).toHaveCount(0);

	const renamed = `${store.storeName} 改名`;
	await name.fill(renamed);
	await page.getByRole("button", { name: "儲存商店資訊" }).click();
	await expect(page.getByText("商店資訊已儲存")).toBeVisible();
	await expect.poll(publicHtml).toContain(renamed);
});
