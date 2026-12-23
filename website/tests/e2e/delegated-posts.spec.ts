import { expect, type Page, test } from "@playwright/test";
import {
	delegatedStoreFixture,
	E2E_ADMIN_TOKEN,
} from "./helpers/fake-delegation-upstream";
import { gotoStreamed } from "./helpers/streamed-navigation";
import { workspaceBaseUrl } from "./helpers/workspace-origin";

test.use({
	extraHTTPHeaders: { "cf-access-jwt-assertion": E2E_ADMIN_TOKEN },
});

async function open(
	page: Page,
	baseURL: string | undefined,
	path: string,
	options?: { postsLimited: boolean },
) {
	const store = delegatedStoreFixture(options);
	await gotoStreamed(
		page,
		`${workspaceBaseUrl(baseURL)}/adm/${store.sessionId}/${path}`,
	);
	return store;
}

function createCalls(page: Page) {
	const calls: string[] = [];
	page.on("request", (request) => {
		if (request.url().includes("SocialAppService/CreatePost"))
			calls.push(request.postData() ?? "");
	});
	return calls;
}

test("a delegate saves one draft for a double submit", {
	tag: ["@ui"],
}, async ({ page, baseURL }) => {
	const calls = createCalls(page);
	await open(page, baseURL, "posts/new");
	await page.getByRole("radio", { name: "存成草稿" }).check();
	await page.getByLabel("貼文內容").fill("代行草稿");
	await page.getByRole("button", { name: "存成草稿", exact: true }).dblclick();
	await expect(page).toHaveURL(/\/posts$/);
	expect(calls).toHaveLength(1);
	await expect(page.getByRole("button", { name: "草稿 1" })).toBeVisible();
});

test("a delegate with publish and delete gets the scheduled row actions", {
	tag: ["@ui"],
}, async ({ page, baseURL, isMobile }) => {
	test.skip(isMobile, "the phone layout keeps row actions in a disclosure");
	await open(page, baseURL, "posts");
	for (const name of ["改期", "取消排程", "刪除"])
		await expect(page.getByRole("button", { name })).toBeVisible();
});

test("a delegate with the delete capability removes a post", {
	tag: ["@ui"],
}, async ({ page, baseURL, isMobile }) => {
	test.skip(isMobile, "the phone layout keeps row actions in a disclosure");
	await open(page, baseURL, "posts");
	page.on("dialog", (dialog) => void dialog.accept());
	const remove = page.getByRole("button", { name: "刪除" });
	await expect(remove).toHaveCount(1);
	await remove.click();
	await expect(remove).toHaveCount(0);
});

test("a delegate without publish or delete can only draft and edit", {
	tag: ["@ui"],
}, async ({ page, baseURL, isMobile }) => {
	test.skip(isMobile, "the phone layout keeps row actions in a disclosure");
	const store = await open(page, baseURL, "posts", { postsLimited: true });
	await expect(page.getByRole("link", { name: "編輯" })).toBeVisible();
	for (const name of ["改期", "取消排程", "刪除"])
		await expect(page.getByRole("button", { name })).toHaveCount(0);

	await gotoStreamed(
		page,
		`${workspaceBaseUrl(baseURL)}/adm/${store.sessionId}/posts/new`,
	);
	await expect(page.getByRole("radio")).toHaveCount(1);
	await expect(page.getByText(/只能存成草稿/)).toBeVisible();
});
