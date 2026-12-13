import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { nextSummaryTabIndex } from "../features/seller-center/components/SummaryStatCard";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const PRODUCTS = "features/seller-center/products/ProductsPage.tsx";
const SUMMARY_STAT_CARD =
	"features/seller-center/components/SummaryStatCard.tsx";
const SELLER_CSS = "styles/features/seller-center.css";

function source(path: string): string {
	return readFileSync(join(ROOT, path), "utf8");
}

function statsRegion(text: string): string {
	const start = text.indexOf("<SummaryStatCard");
	const end = text.indexOf('<section className="seller-products__panel">');
	assert.ok(start !== -1 && end > start, "找不到摘要列那一段 JSX");
	return text.slice(start, end);
}

test("摘要列對店主與代行是同一組五張卡，沒有 delegated 守衛", () => {
	const text = source(PRODUCTS);
	const region = statsRegion(text);
	assert.equal([...region.matchAll(/<SummaryStatCard/g)].length, 5);
	assert.doesNotMatch(region, /delegated/);
	assert.doesNotMatch(text, /\.mode\s*[!=]==\s*"delegated"/);
	assert.match(region, /label="下架中"/);
	assert.match(region, /setStatusFilter\("archived"\)/);
	assert.match(region, /label="庫存預警"/);
});

test("數字來自 CountMyProducts 的 KPI，下架數去數 ARCHIVED，不是恆為 0", () => {
	const text = source(PRODUCTS);
	assert.match(text, /useMyProductKpi\(\)/);
	assert.match(text, /summaryStats\?\.archived/);
	const kpi = source("lib/products/kpi.ts");
	assert.match(kpi, /status: ProductStatus\.ARCHIVED/);
	assert.match(kpi, /stockStatus: StockStatus\.LOW/);
});

test("五張卡在桌面維持五欄，手機則採用訂單同款緊湊單列", () => {
	const text = source(PRODUCTS);
	assert.ok(
		text.includes("seller-inventory__stats--5"),
		"五張卡的那一列必須帶上 --5 變體，否則第五張會自己佔滿第二列的 1/4 寬",
	);
	assert.match(
		text,
		/seller-inventory__stats seller-summary-rail seller-summary-rail--compact-phone/,
		"商品摘要列必須加入手機緊湊變體，避免五張大卡只露出兩張",
	);

	const css = readFileSync(join(ROOT, SELLER_CSS), "utf8");
	const variant = css.indexOf(".seller-inventory__stats--5 {");
	assert.ok(variant !== -1, "缺少 .seller-inventory__stats--5");
	assert.match(
		css.slice(variant, variant + 160),
		/grid-template-columns:\s*repeat\(5, minmax\(0, 1fr\)\);/,
	);
	const narrow = css.search(
		/@media \(max-width: 1100px\) \{\s*\.seller-inventory__stats \{/,
	);
	assert.ok(narrow !== -1, "找不到 ≤1100px 的兩欄規則");
	const mobileRail = css.indexOf(
		"@media (max-width: 960px) {\n\t:is(\n\t\t.seller-shell .seller-summary-rail,",
	);
	assert.ok(mobileRail !== -1, "找不到 ≤960px 的摘要卡水平滑軌規則");
	assert.ok(
		variant < narrow && narrow < mobileRail,
		"桌面五欄、窄版兩欄與手機水平滑軌的 CSS 順序不正確",
	);
	const phoneTiles = css.indexOf(
		"@media (max-width: 540px) {\n\t.seller-shell .seller-inventory__stats.seller-summary-rail--compact-phone",
	);
	assert.ok(phoneTiles > mobileRail, "手機緊湊覆寫必須放在通用滑軌之後");
	assert.match(
		css.slice(phoneTiles),
		/@media \(max-width: 540px\)[\s\S]*seller-summary-rail--compact-phone\.seller-inventory__stats--5\s*\{[^}]*grid-template-columns:\s*repeat\(5, minmax\(64px, 1fr\)\)/,
		"手機賣家側的五張卡必須維持單列，不得掉到第二列",
	);
});

test("商品摘要 tablist 使用 roving tabIndex，並宣告水平鍵盤操作", () => {
	const text = source(PRODUCTS);
	assert.match(text, /aria-orientation="horizontal"/);
	assert.match(text, /onKeyDown=\{handleSummaryTabKeyDown\}/);
	assert.match(text, /nextSummaryTabIndex\(/);
	assert.match(text, /nextTab\.focus\(\);\s*nextTab\.click\(\);/s);
	assert.equal(
		[...statsRegion(text).matchAll(/tabIndex=\{activeFilter ===/g)].length,
		5,
		"五張可能出現的商品狀態卡都必須由選取狀態控制 Tab 停駐點",
	);

	const card = source(SUMMARY_STAT_CARD);
	assert.match(
		card,
		/role="tab"[\s\S]*aria-selected=\{active\}[\s\S]*tabIndex=\{tabIndex\}/,
	);
});

test("商品摘要方向鍵會換卡並在首尾循環，Home／End 直達兩端", () => {
	assert.equal(nextSummaryTabIndex("ArrowRight", 1, 5), 2);
	assert.equal(nextSummaryTabIndex("ArrowRight", 4, 5), 0);
	assert.equal(nextSummaryTabIndex("ArrowLeft", 3, 5), 2);
	assert.equal(nextSummaryTabIndex("ArrowLeft", 0, 5), 4);
	assert.equal(nextSummaryTabIndex("Home", 3, 5), 0);
	assert.equal(nextSummaryTabIndex("End", 1, 5), 4);
	assert.equal(nextSummaryTabIndex("Enter", 1, 5), null);
	assert.equal(nextSummaryTabIndex("ArrowRight", -1, 5), null);
	assert.equal(nextSummaryTabIndex("ArrowRight", 0, 0), null);
});
