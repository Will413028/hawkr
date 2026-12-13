import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));

function source(relativePath: string): string {
	return readFileSync(path.join(root, relativePath), "utf8");
}

const products = source("features/seller-center/products/ProductsPage.tsx");
const inventory = source("features/seller-center/inventory/InventoryPage.tsx");

test("商品與庫存保留桌面表格，手機改用單一展開 disclosure 清單", () => {
	for (const page of [products, inventory]) {
		assert.match(page, /seller-mobile-disclosure-desktop/);
		assert.match(page, /<SellerMobileDisclosureList/);
		assert.match(page, /getKey=\{[a-zA-Z]+DisclosureKey\}/);
		assert.match(page, /getSummary=\{[a-zA-Z]+DisclosureSummary\}/);
		assert.match(page, /renderDetails=\{renderMobile[A-Za-z]+Details\}/);
		assert.match(page, /resetKey=\{`\$\{/);
	}
});

test("商品摘要只放正式圖片、名稱、價格與唯讀狀態，操作留在展開區", () => {
	assert.match(
		products,
		/function productDisclosureSummary[\s\S]*leading:[\s\S]*imageUri\([\s\S]*title: name,[\s\S]*meta: priceSummaryText\(product\),[\s\S]*status:[\s\S]*<ShelfStatusControl/s,
	);
	assert.match(products, /className="seller-mobile-disclosure__actions"/);
	assert.match(products, /className="seller-mobile-disclosure__detail-row"/);

	const detailsStart = products.indexOf("const renderMobileProductDetails");
	const detailsEnd = products.indexOf("\n\treturn (", detailsStart);
	const details = products.slice(detailsStart, detailsEnd);
	assert.match(details, /\{canPublish && \(/);
	assert.match(details, /aria-label=\{`選取 \$\{productName\}`\}/);
	assert.match(details, /checked=\{selectedIds\.includes\(p\.id\)\}/);
	assert.doesNotMatch(
		products.slice(
			products.indexOf("function productDisclosureSummary"),
			products.indexOf("function RatingCell"),
		),
		/type="checkbox"/,
		"批次勾選不可嵌入整列 summary button",
	);
});

test("庫存摘要只放商品與總庫存，展開顯示逐規格庫存調整與編輯入口", () => {
	assert.match(
		inventory,
		/const inventoryDisclosureSummary[\s\S]*title: name,[\s\S]*meta: t\("stockUnits", \{ count: p\.totalStock \}\)/s,
	);
	assert.match(inventory, /<SkuStockPanel/);
	assert.match(inventory, /deferDetailsUntilExpanded/);
	assert.match(inventory, /<ProductEditLink/);
	assert.doesNotMatch(inventory, /seller-repo|fetchProducts|Sparkline/);
});

test("庫存手機工具列與商品清單同層，保留數量、搜尋與狀態篩選", () => {
	assert.match(
		inventory,
		/className="seller-inventory__mobile-toolbar-title"[\s\S]*t\("shown"/s,
	);
	assert.match(
		inventory,
		/seller-orders__search seller-inventory__mobile-search/,
	);
	assert.match(inventory, /aria-label=\{t\("filterLabel"\)\}/);
	assert.match(
		inventory,
		/className="seller-inventory__card seller-mobile-disclosure-desktop"/,
	);
	assert.doesNotMatch(
		inventory,
		/SellerMobileDisclosureList[\s\S]*className="p-2\.5"/s,
	);
});
