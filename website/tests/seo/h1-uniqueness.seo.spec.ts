import { expect, test } from "@playwright/test";

import { discoverLiveEntity, resolveSellerCanonicalId } from "./_helpers";

test.describe("h1 uniqueness (on-demand SEO entity pages)", () => {
	test("each entity page renders exactly one <h1> in the final DOM", async ({
		page,
		request,
	}) => {
		const productId = await discoverLiveEntity(request, "product");
		const storeId = await discoverLiveEntity(request, "seller");
		if (!productId || !storeId) {
			console.log("[skip] 目錄不可達或沒有 product/seller id，略過 h1 檢查");
			test.skip(true, "the catalogue is unreachable or empty");
			return;
		}
		const sellerId = await resolveSellerCanonicalId(request, storeId);

		const urls = [
			`/products/${productId}`,
			`/sellers/${sellerId}`,
			`/sellers/${sellerId}/posts`,
			`/sellers/${sellerId}/reviews`,
			`/sellers/${sellerId}/messages`,
		];

		for (const url of urls) {
			await page.goto(url, { waitUntil: "networkidle" });
			await page.waitForTimeout(1000);
			const count = await page.locator("h1").count();
			expect(count, `${url} 最終 DOM 應只有 1 個 <h1>`).toBe(1);
		}
	});
});
