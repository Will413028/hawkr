import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { minorToMoney } from "@hawkr/api/proto/money";
import { formatProductPriceRange } from "../src/lib/product-price";

const twd = (minor: number) => minorToMoney("TWD", minor);

test("0 是無價格的表達，不得印成 NT$ 0", () => {
	assert.equal(formatProductPriceRange(twd(0), twd(0)), "--");
	assert.equal(formatProductPriceRange(twd(0), undefined), "--");
	assert.equal(formatProductPriceRange(undefined, twd(0)), "--");
	assert.equal(formatProductPriceRange(twd(0), twd(250)), "NT$ 250");
	assert.equal(formatProductPriceRange(twd(250), twd(0)), "NT$ 250");
});

test("兩端皆缺席時回佔位符而非空白或 undefined", () => {
	assert.equal(formatProductPriceRange(undefined, undefined), "--");
	assert.equal(formatProductPriceRange(null, null), "--");
});

test("USD 價格印自己的幣別與小數位", () => {
	assert.equal(
		formatProductPriceRange(
			{ currencyCode: "USD", units: BigInt(5), nanos: 500_000_000 },
			undefined,
		),
		"US$ 5.50",
	);
});

test("表外幣別丟錯，不印成 NT$", () => {
	assert.throws(() =>
		formatProductPriceRange(
			{ currencyCode: "JPY", units: BigInt(5), nanos: 0 },
			undefined,
		),
	);
});

test("負數同樣視為無價格", () => {
	assert.equal(formatProductPriceRange(twd(-100), twd(-50)), "--");
});

test("單一價格與區間的格式，含千分位", () => {
	assert.equal(formatProductPriceRange(twd(100), twd(100)), "NT$ 100");
	assert.equal(
		formatProductPriceRange(twd(100), twd(250)),
		"NT$ 100 - NT$ 250",
	);
	assert.equal(
		formatProductPriceRange(twd(1200), twd(35000)),
		"NT$ 1,200 - NT$ 35,000",
	);
	assert.equal(formatProductPriceRange(twd(1200), twd(1200)), "NT$ 1,200");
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
