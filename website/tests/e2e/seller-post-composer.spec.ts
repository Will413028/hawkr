import { readFileSync } from "node:fs";
import { expect, type Page, test } from "@playwright/test";
import { createPostShelf, type ShelfPost } from "./helpers/fake-post-shelf";
import {
	connectRequestMessage,
	fulfillConnect,
	mockMyKyc,
	mockMyStore,
	seedStoredActiveRole,
	setupGatewayMocks,
	socialMethod,
} from "./helpers/mock-gateway";
import { gotoStreamed } from "./helpers/streamed-navigation";

const SELLER_ID = "90010002";
const EN = JSON.parse(
	readFileSync(new URL("../../messages/en.json", import.meta.url), "utf8"),
);
const ONE_PIXEL_PNG = Buffer.from(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
	"base64",
);
const SCHEDULED: ShelfPost = {
	id: "11111111-1111-4111-8111-111111111111",
	body: "排程中的貼文",
	status: "POST_STATUS_DRAFT",
	publishTime: "2030-01-01T04:00:00Z",
	etag: "3",
};

function taipeiInputDaysFromNow(days: number): string {
	const day = new Date(Date.now() + days * 86_400_000)
		.toISOString()
		.slice(0, 10);
	return `${day}T20:00`;
}

async function open(
	page: Page,
	baseURL: string,
	path: string,
	seed: ShelfPost[] = [],
	uploadStatus = 200,
) {
	const shelf = createPostShelf(seed);
	await page.route("**/api/v1/**", (route) =>
		route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({ code: 0, data: {} }),
		}),
	);
	await setupGatewayMocks(page, {
		identity: { accountId: SELLER_ID, roles: ["seller"] },
		session: "identity",
	});
	await mockMyStore(page, { id: SELLER_ID, storeName: "貼文測試商店" });
	await mockMyKyc(page, { status: "APPROVED" });
	for (const method of [
		"ListMyPosts",
		"GetStoreSocialSummary",
		"CreatePost",
		"SchedulePost",
		"CancelPostSchedule",
	]) {
		await page.route(socialMethod("SocialAppService", method), (route) =>
			fulfillConnect(route, shelf.answer(method, connectRequestMessage(route))),
		);
	}
	const media: Record<string, unknown> = {
		BeginUpload: {
			stagedToken: "stg-e2e",
			uploadUrl: `${baseURL}/e2e-upload`,
			uploadHeaders: {},
		},
		CompleteUpload: {},
		GetUpload: { state: "UPLOAD_STATE_READY" },
	};
	for (const [method, body] of Object.entries(media)) {
		await page.route(
			new RegExp(
				`/api/connect/hawkr\\.media\\.v1alpha1\\.MediaAppService/${method}(?:\\?|$)`,
			),
			(route) => fulfillConnect(route, body),
		);
	}
	await page.route("**/e2e-upload", (route) =>
		route.fulfill({ status: uploadStatus }),
	);
	await page
		.context()
		.addCookies([{ name: "hk_session", value: "opaque", url: baseURL }]);
	await seedStoredActiveRole(page, "seller");
	await gotoStreamed(page, path);
	await expect(
		page.locator('[data-auth-status]:not([data-auth-status="unknown"])'),
	).toBeAttached();
	return shelf;
}

test.describe("seller post composer", { tag: ["@ui"] }, () => {
	test("schedules a new post with one create call", async ({
		page,
		baseURL,
	}) => {
		if (!baseURL) throw new Error("Playwright baseURL is required");
		const shelf = await open(page, baseURL, "/seller-center/posts/new");
		await page.getByLabel("貼文內容").fill("週末到貨 #椪柑");
		await page.locator('input[type="file"]').setInputFiles({
			name: "post.png",
			mimeType: "image/png",
			buffer: ONE_PIXEL_PNG,
		});
		await page.getByRole("button", { name: /^(確認上傳|完成)$/ }).click();
		await expect(page.getByRole("dialog")).toHaveCount(0);
		await page.getByRole("radio", { name: "排程發布" }).check();
		await page.getByLabel("發布時間").fill(taipeiInputDaysFromNow(3));
		await page.getByRole("button", { name: "排程發布", exact: true }).click();

		await expect(page).toHaveURL(/\/seller-center\/posts$/);
		const creates = shelf.callsTo("CreatePost");
		expect(creates).toHaveLength(1);
		expect(creates[0]?.message.imageStagedToken).toBe("stg-e2e");
		expect(creates[0]?.message.publishTime).toBeTruthy();
		expect(creates[0]?.message.publishNow).toBeUndefined();
		expect(shelf.callsTo("SchedulePost")).toHaveLength(0);
	});

	test("shows an upload failure in English on the English pages", async ({
		page,
		baseURL,
	}) => {
		if (!baseURL) throw new Error("Playwright baseURL is required");
		const shelf = await open(
			page,
			baseURL,
			"/en/seller-center/posts/new",
			[],
			403,
		);
		await page.getByLabel(EN.seller.postComposer.bodyLabel).fill("In stock");
		await page.locator('input[type="file"]').setInputFiles({
			name: "post.png",
			mimeType: "image/png",
			buffer: ONE_PIXEL_PNG,
		});
		await page
			.getByRole("button", {
				name: new RegExp(`^(${EN.upload.confirmUpload}|${EN.upload.done})$`),
			})
			.click();
		await expect(page.getByRole("dialog")).toHaveCount(0);
		await page
			.getByRole("button", {
				name: EN.seller.postComposer.submitNow,
				exact: true,
			})
			.click();

		await expect(page.getByText(EN.errors.upload.failed)).toBeVisible();
		expect(shelf.callsTo("CreatePost")).toHaveLength(0);
	});

	test("saves a draft without an image, once for a double submit", async ({
		page,
		baseURL,
	}) => {
		if (!baseURL) throw new Error("Playwright baseURL is required");
		const shelf = await open(page, baseURL, "/seller-center/posts/new");
		await page.getByRole("radio", { name: "存成草稿" }).check();
		await page.getByLabel("貼文內容").fill("還在寫");
		await page
			.getByRole("button", { name: "存成草稿", exact: true })
			.dblclick();

		await expect(page).toHaveURL(/\/seller-center\/posts$/);
		expect(shelf.callsTo("CreatePost")).toHaveLength(1);
		expect(shelf.posts).toHaveLength(1);
	});

	test("reschedules and cancels a scheduled post from the list", async ({
		page,
		baseURL,
		isMobile,
	}) => {
		test.skip(isMobile, "the phone layout keeps row actions in a disclosure");
		if (!baseURL) throw new Error("Playwright baseURL is required");
		const shelf = await open(page, baseURL, "/seller-center/posts", [
			SCHEDULED,
		]);
		await page.getByRole("button", { name: "已排程 1" }).click();
		await page.getByRole("button", { name: "改期" }).click();
		await page.getByLabel("新的發布時間").fill(taipeiInputDaysFromNow(5));
		await page.getByRole("button", { name: "儲存新時間" }).click();
		await expect.poll(() => shelf.callsTo("SchedulePost").length).toBe(1);

		await page.getByRole("button", { name: "取消排程" }).click();
		await expect(page.getByRole("button", { name: "草稿 1" })).toBeVisible();
		await expect(page.getByRole("button", { name: "已排程 0" })).toBeVisible();
		expect(shelf.callsTo("CancelPostSchedule")).toHaveLength(1);
	});
});
