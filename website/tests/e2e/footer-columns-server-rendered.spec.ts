import { expect, test } from "@playwright/test";

const FOOTER_ENDPOINTS = ["/categories/tree", "/SuggestTrendingTags"];

test.describe("footer data columns", { tag: ["@ui"] }, () => {
	test("are read on the server and never fetched from the browser", async ({
		page,
	}) => {
		await page.addInitScript(() => {
			try {
				sessionStorage.setItem("hawkr:initial-loader-seen", "1");
			} catch {}
		});

		const browserReads: string[] = [];
		page.on("request", (request) => {
			const { pathname } = new URL(request.url());
			if (FOOTER_ENDPOINTS.some((endpoint) => pathname.endsWith(endpoint))) {
				browserReads.push(pathname);
			}
		});

		await page.goto("/", { waitUntil: "load" });

		const categoryColumn = page
			.locator("footer")
			.locator("details", { hasText: "商品分類" })
			.first();
		await expect(categoryColumn).toBeVisible();

		await page.evaluate(() =>
			window.scrollTo(0, document.documentElement.scrollHeight),
		);
		await expect(categoryColumn.locator("a").first()).toBeVisible();
		await page.waitForTimeout(1_000);

		expect(
			Array.from(new Set(browserReads)),
			"footer columns fetched their content from the browser instead of being read on the server",
		).toEqual([]);
	});
});
