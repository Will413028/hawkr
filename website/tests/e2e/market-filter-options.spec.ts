import { expect, type Page, test } from "@playwright/test";
import {
	catalogPublicMethod,
	connectRequestMessage,
	fulfillConnect,
	setupGatewayMocks,
} from "./helpers/mock-gateway";

test.setTimeout(150_000);

async function openChooser(page: Page) {
	if ((page.viewportSize()?.width ?? 1280) <= 840) {
		await page.locator(".market-list-sidebar__toggle").click();
	}
	await page.locator(".market-category-popover__trigger").click();
	return page.getByRole("dialog", { name: "分類篩選" });
}

test("checking a category updates the counts and the chooser button", {
	tag: ["@ui"],
}, async ({ page }) => {
	await setupGatewayMocks(page);
	await page.route(catalogPublicMethod("SearchProducts"), (route) => {
		void fulfillConnect(route, { products: [], nextPageToken: "" });
	});
	await page.route(catalogPublicMethod("GetProductFilterOptions"), (route) => {
		const filter = connectRequestMessage(route).filter as
			| { categoryIds?: string[] }
			| undefined;
		const filtered = Boolean(filter?.categoryIds?.length);
		void fulfillConnect(route, {
			categories: [
				{ categoryId: "e2e-leafy", productCount: 3 },
				{ categoryId: "e2e-root", productCount: 4 },
			],
			onSaleProductCount: filtered ? 1 : 2,
			totalSize: filtered ? 3 : 7,
			totalSizeIsLowerBound: false,
		});
	});

	await expect(async () => {
		await page.goto("/market/products", { waitUntil: "load" });
		const dialog = await openChooser(page);
		await expect(dialog.getByRole("button", { name: /蔬菜/ })).toBeVisible({
			timeout: 2_000,
		});
	}).toPass({ timeout: 100_000, intervals: [5_000] });

	const dialog = page.getByRole("dialog", { name: "分類篩選" });
	const onSale = page.getByRole("checkbox", { name: /只看特價/ });
	await expect(onSale).toHaveAccessibleName(/2 件商品/);
	await expect(
		dialog.getByRole("button", { name: "顯示 7 件商品" }),
	).toBeVisible();

	await dialog
		.locator("label.market-category-popover__checkbox")
		.filter({ hasText: "葉菜" })
		.click();

	await expect(page).toHaveURL(/(?:\?|&)categories=e2e-leafy(?:&|$)/);
	await expect(
		dialog.getByRole("button", { name: "顯示 3 件商品" }),
	).toBeVisible();
	await expect(onSale).toHaveAccessibleName(/1 件商品/);
});
