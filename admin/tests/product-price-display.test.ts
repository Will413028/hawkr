import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { formatProductPriceRange } from "../src/lib/product-price";

test('"0" 是無價格的表達，不得印成 NT$ 0', () => {
	assert.equal(formatProductPriceRange("0", "0"), "--");
	assert.equal(formatProductPriceRange("0", undefined), "--");
	assert.equal(formatProductPriceRange(undefined, "0"), "--");
	assert.equal(formatProductPriceRange("0", "250"), "NT$ 250");
	assert.equal(formatProductPriceRange("250", "0"), "NT$ 250");
});

test("兩端皆缺席時回佔位符而非空白或 undefined", () => {
	assert.equal(formatProductPriceRange(undefined, undefined), "--");
	assert.equal(formatProductPriceRange(null, null), "--");
	assert.equal(formatProductPriceRange("abc", "abc"), "--");
	assert.equal(formatProductPriceRange("", ""), "--");
});

test("負數同樣視為無價格", () => {
	assert.equal(formatProductPriceRange("-100", "-50"), "--");
});

test("單一價格與區間的格式，含千分位", () => {
	assert.equal(formatProductPriceRange("100", "100"), "NT$ 100");
	assert.equal(formatProductPriceRange("100", "250"), "NT$ 100 - NT$ 250");
	assert.equal(
		formatProductPriceRange("1200", "35000"),
		"NT$ 1,200 - NT$ 35,000",
	);
	assert.equal(formatProductPriceRange("1200", "1200"), "NT$ 1,200");
	assert.equal(formatProductPriceRange(1200, 1200), "NT$ 1,200");
	assert.equal(
		formatProductPriceRange(BigInt(1200), BigInt(35000)),
		"NT$ 1,200 - NT$ 35,000",
	);
	assert.equal(formatProductPriceRange(BigInt(0), BigInt(0)), "--");
});

const PAGES = [
	"src/app/admin/products/page.tsx",
	"src/app/admin/merchants/[id]/page.tsx",
];

test("兩張商品表格都走同一個 helper，沒有裸插值", () => {
	for (const rel of PAGES) {
		const src = readFileSync(join(process.cwd(), rel), "utf8");
		assert.ok(
			src.includes("formatProductPriceRange(p.minPrice, p.maxPrice)"),
			`${rel} 沒有透過 formatProductPriceRange 輸出價格區間`,
		);
		assert.ok(
			!/NT\$\s*\{?\s*p\.(min|max)Price/.test(src),
			`${rel} 仍有裸插值的價格輸出（NT$ {p.priceMin...}），"0" 會被印成 NT$ 0`,
		);
		assert.ok(
			!/function\s+formatPriceRange/.test(src),
			`${rel} 不應自己再定義一份價格區間 formatter`,
		);
	}
});
