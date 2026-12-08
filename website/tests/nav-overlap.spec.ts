import {
	type APIRequestContext,
	expect,
	type Page,
	test,
} from "@playwright/test";
import { discoverLiveEntity } from "./seo/_helpers";

const SORT_NAV_MIN_WIDTH = 769;

async function getNavBottom(page: Page) {
	const navInner = page.locator(".site-nav__inner");
	await expect(navInner).toBeVisible();
	const box = await navInner.boundingBox();
	if (!box) throw new Error("Nav bounding box not found");
	return box.y + box.height;
}

async function getLiveSellerPath(request: APIRequestContext) {
	const sellerId = await discoverLiveEntity(request, "seller");
	expect(
		sellerId,
		"Recommended sellers should provide a live seller id",
	).not.toBeNull();
	return `/sellers/${sellerId}`;
}

function expectSellerCoverAspect(box: { width: number; height: number }) {
	expect(
		box.width / box.height,
		`Seller cover should stay 4:1, received ${box.width}×${box.height}`,
	).toBeCloseTo(4, 2);
}

test("seller cover keeps 4:1 across responsive widths", {
	tag: ["@ui", "@live"],
}, async ({ page, request }) => {
	await page.goto(await getLiveSellerPath(request));
	const cover = page.locator(".hkui-seller-profile__cover");
	await expect(cover).toBeVisible();

	for (const width of [320, 390, 768, 1440]) {
		await page.setViewportSize({ width, height: 900 });
		const coverBox = await cover.boundingBox();
		if (!coverBox) {
			throw new Error(`Seller hero cover missing at ${width}px viewport`);
		}
		expectSellerCoverAspect(coverBox);
	}
});

test.describe("Nav / content overlap regression", {
	tag: ["@ui", "@live"],
}, () => {
	test("seller page: hero cover is below nav bottom", async ({
		page,
		request,
	}) => {
		await page.goto(await getLiveSellerPath(request));

		const navBottom = await getNavBottom(page);
		const cover = page.locator(".hkui-seller-profile__cover");
		await expect(cover).toBeVisible();
		const coverBox = await cover.boundingBox();
		if (!coverBox) throw new Error("Seller hero cover bounding box not found");
		expectSellerCoverAspect(coverBox);

		expect(
			coverBox.y,
			`Seller hero cover top (${coverBox.y}px) should be ≥ nav bottom (${navBottom}px)`,
		).toBeGreaterThanOrEqual(navBottom);
	});

	test("seller page: back button is below nav bottom", async ({
		page,
		request,
	}) => {
		await page.goto(await getLiveSellerPath(request));

		const navBottom = await getNavBottom(page);
		await expect(page.locator(".hkui-seller-profile__cover")).toBeVisible();
		const backBtn = page.locator(".hkui-seller-profile__back");
		await expect(backBtn).toBeVisible();
		const backBox = await backBtn.boundingBox();
		if (!backBox) throw new Error("Back button bounding box not found");

		expect(
			backBox.y,
			`Back button top (${backBox.y}px) should be ≥ nav bottom (${navBottom}px)`,
		).toBeGreaterThanOrEqual(navBottom);
	});

	test("products page: first visible content is below nav bottom", async ({
		page,
		viewport,
	}) => {
		test.skip(
			!viewport || viewport.width < SORT_NAV_MIN_WIDTH,
			`排序列在 <${SORT_NAV_MIN_WIDTH}px 是 display:none（market-products-list.css @media max-width:768px）`,
		);

		await page.goto("/products");

		const navBottom = await getNavBottom(page);
		const listHead = page
			.getByRole("navigation", { name: "排序" })
			.locator("..");
		await expect(listHead).toBeVisible();
		const headBox = await listHead.boundingBox();
		if (!headBox) throw new Error("List head bounding box not found");

		expect(
			headBox.y + headBox.height,
			"List head must have content below the nav",
		).toBeGreaterThan(navBottom);
	});
});
