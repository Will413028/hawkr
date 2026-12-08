import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import {
	codeLabel,
	SHIPPING_METHOD_LABEL,
	ShippingMethod,
} from "../src/lib/codemeta";

const projectRoot = dirname(dirname(fileURLToPath(import.meta.url)));
const SRC = join(projectRoot, "src");

const EXCLUDED_DIRS = [join(SRC, "lib", "codemeta")];

const PROVIDER_PREDICATE = /\bisTaqbin\w*|\bLGS_TYPE\s*\.|\blgsType\s*===?/g;

const PROVIDER_NAME_TERNARY =
	/\?\s*(["'])[^"'\n]*(黑貓|7-?11|賣貨便|超商|宅配)[^"'\n]*\1\s*:/g;

function collectSourceFiles(dir: string): string[] {
	const out: string[] = [];
	for (const entry of readdirSync(dir, { withFileTypes: true })) {
		const full = join(dir, entry.name);
		if (EXCLUDED_DIRS.some((d) => full.startsWith(d))) continue;
		if (entry.isDirectory()) {
			out.push(...collectSourceFiles(full));
		} else if (/\.tsx?$/.test(entry.name)) {
			out.push(full);
		}
	}
	return out;
}

test("掃描範圍真的存在且真的被走過（對照組）", () => {
	assert.ok(existsSync(SRC), `掃描根目錄不存在：${SRC}`);
	const files = collectSourceFiles(SRC);
	assert.ok(files.length > 100, `只掃到 ${files.length} 個檔，範圍不對`);
	const corpus = files.map((f) => readFileSync(f, "utf8")).join("\n");
	assert.ok(
		corpus.includes("SHIPPING_METHOD_LABEL"),
		"掃到的內容裡找不到確知存在的字串，掃描沒有真的讀到檔案",
	);
});

test("src/ 沒有任何物流 provider 的二元 fallback", () => {
	const offenders: string[] = [];
	for (const file of collectSourceFiles(SRC)) {
		const source = readFileSync(file, "utf8");
		for (const re of [PROVIDER_PREDICATE, PROVIDER_NAME_TERNARY]) {
			for (const m of source.matchAll(re)) {
				const line = source.slice(0, m.index).split("\n").length;
				offenders.push(
					`${relative(projectRoot, file)}:${line}  ${m[0].trim()}`,
				);
			}
		}
	}
	assert.deepEqual(
		offenders,
		[],
		[
			"發現 provider 二元 fallback：",
			...offenders,
			"",
			"分流一律 switch + default，default 走「未知配送方式」顯示：",
			"  switch (method) { case ShippingMethod.TAQBIN: …; default: /* 未知 */ }",
			"顯示文字一律 codeLabel(SHIPPING_METHOD_LABEL, method) —— 空回「—」、未知回原碼。",
		].join("\n"),
	);
});

test("偵測式本身有鑑別力（抓得到刻意造出來的違規，且不誤報說明文字）", () => {
	const planted = [
		"const lgsType = isTaqbin ? LGS_TYPE.HOME : LGS_TYPE.C2C;",
		'<span>{isTaqbinMethod(m) ? "黑貓宅配" : "7-11 賣貨便"}</span>',
	].join("\n");
	assert.ok(
		[...planted.matchAll(PROVIDER_PREDICATE)].length >= 2,
		"述詞偵測式抓不到已知的違規樣本",
	);
	assert.equal(
		[...planted.matchAll(PROVIDER_NAME_TERNARY)].length,
		1,
		"三元偵測式抓不到已知的違規樣本",
	);

	const legit = [
		"// shippingMethod 是 CodeMeta 的數字 Value（3001＝黑貓宅急便、3201＝常溫）",
		"<span>{codeLabel(SHIPPING_METHOD_LABEL, o.shippingMethod)}</span>",
	].join("\n");
	assert.deepEqual([...legit.matchAll(PROVIDER_PREDICATE)], []);
	assert.deepEqual([...legit.matchAll(PROVIDER_NAME_TERNARY)], []);
});

test("codeLabel 對未知／空的配送方式不得回傳任何已知物流商的名稱", () => {
	const knownLabels = Object.values(SHIPPING_METHOD_LABEL);

	for (const empty of ["", null, undefined]) {
		const label = codeLabel(SHIPPING_METHOD_LABEL, empty);
		assert.equal(label, "—");
		assert.ok(!knownLabels.includes(label), `空值被畫成了 ${label}`);
	}

	for (const unknown of ["3999", "SOME_NEW_CARRIER"]) {
		const label = codeLabel(SHIPPING_METHOD_LABEL, unknown);
		assert.equal(label, unknown);
		assert.ok(!knownLabels.includes(label), `未知碼被畫成了 ${label}`);
	}
});

test("新通路各有自己的標籤，不會被畫成 7-11 店到店", () => {
	for (const value of [ShippingMethod.MERCHANT_DELIVERY]) {
		const label = codeLabel(SHIPPING_METHOD_LABEL, value);
		assert.notEqual(label, value, `${value} 沒有標籤（碼表拷貝未同步？）`);
		assert.notEqual(
			label,
			SHIPPING_METHOD_LABEL[ShippingMethod.SEVEN_ELEVEN_STORE_PICKUP],
			`${value} 被畫成了 7-11 店到店`,
		);
		assert.notEqual(
			label,
			SHIPPING_METHOD_LABEL[ShippingMethod.TAQBIN],
			`${value} 被畫成了黑貓`,
		);
	}
});
