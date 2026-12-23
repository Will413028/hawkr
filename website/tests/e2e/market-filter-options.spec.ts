import { expect, test } from "@playwright/test";
import {
	catalogPublicMethod,
	connectRequestMessage,
	fulfillConnect,
	setupGatewayMocks,
} from "./helpers/mock-gateway";

test("changing a filter updates the counts and the chooser button", {
	tag: ["@ui"],
}, async ({ page }) => {
	await setupGatewayMocks(page);
	const onSaleOnly = (message: Record<string, unknown>) =>
		Boolean((message.filter as { onSale?: boolean } | undefined)?.onSale);
	await page.route(catalogPublicMethod("SearchProducts"), (route) => {
		void fulfillConnect(route, {
			products: [],
			nextPageToken: "",
			totalSize: onSaleOnly(connectRequestMessage(route)) ? 3 : 7,
			totalSizeIsLowerBound: false,
		});
	});
	await page.route(catalogPublicMethod("GetProductFilterOptions"), (route) => {
		void fulfillConnect(route, {
			categories: [],
			onSaleProductCount: 3,
			totalSize: onSaleOnly(connectRequestMessage(route)) ? 3 : 7,
			totalSizeIsLowerBound: false,
		});
	});

	await page.goto("/market/products?sort=最新上架");
	if ((page.viewportSize()?.width ?? 1280) <= 840) {
		await page.locator(".market-list-sidebar__toggle").click();
	}
	const chooser = page.locator(".market-category-popover__trigger");
	const dialog = page.getByRole("dialog", { name: "分類篩選" });
	await chooser.click();
	const showAll = dialog.getByRole("button", { name: "顯示 7 件商品" });
	await expect(showAll).toBeVisible();
	await showAll.click();
	await expect(dialog).toBeHidden();

	const onSale = page.getByRole("checkbox", { name: /只看特價/ });
	await expect(onSale).toHaveAccessibleName(/3 件商品/);
	await page
		.locator("label.market-category-popover__checkbox")
		.filter({ hasText: "只看特價" })
		.click();

	await expect(page).toHaveURL(/(?:\?|&)onSale=1(?:&|$)/);
	await expect(onSale).toBeChecked();
	await expect(page.getByText("共 3 件商品", { exact: true })).toBeVisible();
	await chooser.click();
	await expect(
		dialog.getByRole("button", { name: "顯示 3 件商品" }),
	).toBeVisible();
});
