import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("..", import.meta.url));

function css(path: string): string {
	return readFileSync(join(ROOT, path), "utf8")
		.replace(/\/\*[\s\S]*?\*\//g, " ")
		.replace(/\s+/g, " ");
}

function source(path: string): string {
	return readFileSync(join(ROOT, path), "utf8");
}

const DELEGATED_CSS = "styles/features/delegated-operations.css";
const SELLER_CSS = "styles/features/seller-center.css";
const SELLER_SHARE_CARD_CSS = "styles/features/seller-share-card.css";

test("移除圖片鈕的樣式不得套到「新增圖片」那一格", () => {
	const text = css(DELEGATED_CSS);
	assert.ok(
		text.includes(
			".adm-product-edit__images > li:not(.adm-product-edit__image-add) > button",
		),
		"這條規則必須排除 .adm-product-edit__image-add，否則上傳鈕會被縮成右上角小圓並被切字",
	);
	assert.ok(
		!/\.adm-product-edit__images > li > button/.test(text),
		"未排除 add 格的 `> li > button` 選擇器不得存在",
	);
});

test("adm-quiet-button 的 dark 補丁必須連 hover 底色一起補", () => {
	const text = css(DELEGATED_CSS);
	const hover = text.match(
		/\[data-theme="dark"\] \.adm-quiet-button:hover \{([^}]*)\}/,
	);
	assert.ok(
		hover,
		"缺少 dark hover 規則 ⇒ hover 會落回近白的 --hkui-primary-50",
	);
	assert.match(
		hover[1],
		/background:/,
		"dark hover 必須自己指定底色，不能沿用 --hkui-primary-50",
	);
});

const INVERSE_FOREGROUND =
	/color\s*:\s*(?:var\(\s*--(?:color-neutral-white|color-neutral-cream|hkui-primary-foreground|hk-text-inverse)\b|#fff\b|#ffffff\b|white\b|rgb\(\s*var\(\s*--color-neutral-white-rgb)/i;

const SKIP_DIRS = new Set([
	"node_modules",
	".next",
	".git",
	"dist",
	"coverage",
	"playwright-report",
	"test-results",
]);

function walk(dir: string, ext: string): string[] {
	const out: string[] = [];
	for (const entry of readdirSync(join(ROOT, dir), { withFileTypes: true })) {
		if (SKIP_DIRS.has(entry.name)) continue;
		const rel = join(dir, entry.name);
		if (entry.isDirectory()) out.push(...walk(rel, ext));
		else if (entry.name.endsWith(ext)) out.push(rel);
	}
	return out;
}

function solidCtaClasses(): Set<string> {
	const found = new Set<string>();
	for (const file of walk("styles", ".css")) {
		const text = css(file);
		for (const rule of text.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
			const body = rule[2];
			if (
				!/(?:^|;)\s*background(?:-color)?\s*:\s*(?!none|transparent)/.test(body)
			)
				continue;
			if (!INVERSE_FOREGROUND.test(body)) continue;
			for (const selector of rule[1].split(",")) {
				const one = selector.trim();
				if (/^\.[A-Za-z0-9_-]+$/.test(one)) found.add(one.slice(1));
			}
		}
	}
	return found;
}

function openingAnchorTags(text: string): { index: number; tag: string }[] {
	const out: { index: number; tag: string }[] = [];
	for (const m of text.matchAll(/<(?:a|Link)(?=[\s/>])/g)) {
		const start = m.index ?? 0;
		let i = start + m[0].length;
		let depth = 0;
		let quote: string | null = null;
		let code = m[0];
		while (i < text.length) {
			const c = text[i];
			if (quote) {
				code += c;
				if (c === "\\") {
					code += text[i + 1] ?? "";
					i += 2;
					continue;
				}
				if (c === quote) quote = null;
				i += 1;
				continue;
			}
			if (c === "/" && text[i + 1] === "/") {
				const end = text.indexOf("\n", i);
				i = end === -1 ? text.length : end;
				code += " ";
				continue;
			}
			if (c === "/" && text[i + 1] === "*") {
				const end = text.indexOf("*/", i + 2);
				i = end === -1 ? text.length : end + 2;
				code += " ";
				continue;
			}
			if (c === '"' || c === "'" || c === "`") quote = c;
			else if (c === "{") depth += 1;
			else if (c === "}") depth -= 1;
			else if (c === ">" && depth === 0) {
				out.push({ index: start, tag: `${code}>` });
				break;
			}
			code += c;
			i += 1;
		}
	}
	return out;
}

test("實心主 CTA 只要是連結就必須帶 data-hkui-button（全 repo）", () => {
	const ctaClasses = solidCtaClasses();
	assert.ok(
		ctaClasses.size >= 20,
		`從 styles/ 推導出的實心 CTA class 只有 ${ctaClasses.size} 個，判準大概壞了`,
	);
	for (const expected of [
		"seller-orders__btn--primary",
		"seller-orders__action",
		"adm-topnav__cta",
		"adm-blocked__link",
	]) {
		assert.ok(
			ctaClasses.has(expected),
			`.${expected} 應該被判為實心 CTA，卻沒進集合`,
		);
	}

	const hasClass = (tag: string, name: string) =>
		new RegExp(`(?<![A-Za-z0-9_-])${name}(?![A-Za-z0-9_-])`).test(tag);

	const optsOut = (tag: string) =>
		/(?:^|\s)data-hkui-button(?=[\s=/>])/.test(tag);

	const offenders: string[] = [];
	let guarded = 0;
	const tsx = ["app", "components", "features"].flatMap((dir) =>
		walk(dir, ".tsx"),
	);
	for (const file of tsx) {
		const text = source(file);
		for (const { index, tag } of openingAnchorTags(text)) {
			const hits = [...ctaClasses].filter((name) => hasClass(tag, name));
			if (hits.length === 0) continue;
			if (optsOut(tag)) {
				guarded += 1;
				continue;
			}
			const line = text.slice(0, index).split("\n").length;
			offenders.push(`${file}:${line} (${hits.sort().join(", ")})`);
		}
	}

	assert.deepEqual(
		offenders,
		[],
		`實心 CTA 連結少了 data-hkui-button ⇒ dark 下白字被換成 #b7cc89：\n  ${offenders.join("\n  ")}`,
	);
	assert.ok(
		guarded >= 10,
		`只掃到 ${guarded} 顆帶標記的實心 CTA 連結，掃描面大概斷了`,
	);
});

test("名片不顯示網址，並保留置中的商店 ID", () => {
	const text = css(SELLER_SHARE_CARD_CSS);
	const storeIdBlock = text.match(
		/\.seller-business-card__store-id \{([^}]*)\}/,
	);
	assert.ok(storeIdBlock, "找不到名片商店 ID 規則");
	assert.doesNotMatch(text, /\.seller-business-card__link(?:\s|\{|\.)/);
	assert.match(storeIdBlock[1], /text-align:\s*center/);
	assert.match(storeIdBlock[1], /font-variant-numeric:\s*tabular-nums/);
});

test("代行商品表的「操作」欄釘在右側", () => {
	const text = css(DELEGATED_CSS);
	const block = text.match(
		/\.seller-products-table--delegated thead th:last-child, \.seller-products-table--delegated tbody td:last-child:not\(\.seller-orders__empty\) \{([^}]*)\}/,
	);
	assert.ok(block, "缺少釘住最後一欄（操作）的規則");
	assert.match(block[1], /position:\s*sticky/);
	assert.match(block[1], /right:\s*0/);
	assert.match(
		block[1],
		/background:/,
		"sticky 格必須有不透明底色，否則捲過去的內容會從底下透出來",
	);
	const page = source("features/seller-center/products/ProductsPage.tsx");
	assert.ok(
		!/請左右捲動查看「狀態」與「操作」欄/.test(page),
		"「操作」已釘住，提示不得再叫人捲它",
	);
});

test("窄視窗的 ADM 橫條：品牌與連結不換行、不被壓縮", () => {
	const text = css(DELEGATED_CSS);
	const narrow = text.match(
		/@media \(max-width: 960px\) \{[\s\S]*?\.adm-topnav/,
	);
	assert.ok(narrow, "找不到 ADM 窄欄的窄視窗區塊");
	const block = narrow[0].match(
		/\.adm-rail__brand, \.adm-rail__link \{([^}]*)\}/,
	);
	assert.ok(block, "缺少品牌與連結的 nowrap 規則");
	assert.match(block[1], /white-space:\s*nowrap/);
	assert.match(block[1], /flex:\s*none/);
});

test("商品縮圖框的底色要透得出主題色，且無圖時有圖示", () => {
	const text = css(SELLER_CSS);
	const block = [
		...text.matchAll(/\.seller-products-table__thumb \{([^}]*)\}/g),
	].find((m) => m[1].includes("background:"));
	assert.ok(block, "找不到宣告 .seller-products-table__thumb 底色的那條規則");
	assert.ok(
		!/rgba\(255,\s*255,\s*255,\s*0\.[5-9]/.test(block[1]),
		"近乎不透明的白會蓋掉 --hkui-content2 ⇒ dark 下是一排亮白方塊",
	);
	assert.match(
		block[1],
		/var\(--hkui-content2\)/,
		"底色必須以主題 token 收尾，才會跟著 dark 走",
	);
	const page = source("features/seller-center/products/ProductsPage.tsx");
	assert.ok(
		/<PostImageIcon size=\{20\} \/>/.test(page),
		"無圖時要畫圖示，不留純色空方塊（讀起來像壞掉）",
	);
});

function cssKeepLines(path: string): string {
	return readFileSync(join(ROOT, path), "utf8").replace(
		/\/\*[\s\S]*?\*\//g,
		"",
	);
}

function topLevelBlock(text: string, selector: string): string | null {
	const re = new RegExp(
		`^${selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")} \\{\\n([\\s\\S]*?)\\n\\}`,
		"m",
	);
	return text.match(re)?.[1] ?? null;
}

function backgroundLayers(block: string): string[] {
	const value = block.match(/(?:^|;)\s*background:\s*([^;]*)/)?.[1];
	if (!value) return [];
	const layers: string[] = [];
	let depth = 0;
	let current = "";
	for (const c of value) {
		if (c === "(") depth += 1;
		else if (c === ")") depth -= 1;
		if (c === "," && depth === 0) {
			layers.push(current.trim());
			current = "";
			continue;
		}
		current += c;
	}
	if (current.trim()) layers.push(current.trim());
	return layers;
}

test("金色情境列必須釘在視窗頂端，且底下要有一層不透明色", () => {
	const text = css(DELEGATED_CSS);
	const bar = text.match(/\.adm-context-bar \{([^}]*)\}/);
	assert.ok(bar, "找不到 .adm-context-bar 規則");
	assert.match(
		bar[1],
		/position:\s*sticky/,
		"設計書要求 Context Bar 固定可見（§5.2／§6.3／§7.1）",
	);
	assert.match(bar[1], /top:\s*0/, "釘在頂端才叫「上方…固定可見」");

	const layers = backgroundLayers(bar[1]);
	assert.ok(
		layers.length >= 2,
		`情境列的 background 只有 ${layers.length} 層 ⇒ 沒有墊底色，捲過去的文字會透出來`,
	);
	const base = layers[layers.length - 1];
	assert.ok(
		!/gradient\(/.test(base) && !/^(transparent|none)$/.test(base),
		`最底層必須是不透明色，實際是 \`${base}\``,
	);
	assert.match(
		base,
		/^var\(--[a-z0-9-]+\)$/,
		"墊底色要引用既有色票，不要寫死字面值",
	);
});

test("情境列與 ADM 窄欄的疊序要明確訂出來，不靠預設值", () => {
	const text = css(DELEGATED_CSS);
	const railZ = text
		.match(/\.adm-rail \{([^}]*)\}/)?.[1]
		.match(/z-index:\s*(-?\d+)/)?.[1];
	const barZ = text
		.match(/\.adm-context-bar \{([^}]*)\}/)?.[1]
		.match(/z-index:\s*(-?\d+)/)?.[1];
	assert.ok(railZ, ".adm-rail 少了 z-index");
	assert.ok(
		barZ,
		"sticky 元素若不宣告 z-index，頁面內任何 positioned 卡片都可能疊在它上面",
	);
	assert.ok(Number(barZ) > 0, "情境列要壓在捲過去的內容之上");
	assert.ok(
		Number(barZ) < Number(railZ),
		`ADM 窄欄是外層 chrome，兩者相碰時該在上面（rail=${railZ}, bar=${barZ}）`,
	);
});

test("店面設定的儲存列在所有寬度都釘住，不只 ≤540px", () => {
	const lines = cssKeepLines(SELLER_CSS);
	const base = topLevelBlock(lines, ".seller-profile__save-bar");
	assert.ok(base, "找不到頂層的 .seller-profile__save-bar 規則");
	assert.match(
		base,
		/position:\s*sticky/,
		"設計書圖 5 的儲存列是固定列；桌機長表單捲到預覽區時送出鈕與代行警語會一起消失",
	);
	assert.match(base, /bottom:\s*0/, "釘在視窗底端");
	assert.match(
		base,
		/background:/,
		"sticky 之後表單會從它下面捲過去，沒有底色就是一層透光的疊層",
	);
	const client = source(
		"features/seller-center/profile/SellerProfileClient.tsx",
	);
	assert.ok(
		/此修改將以平台管理員身分寫入並通知賣家/.test(client),
		"儲存列上的代行警語不得移除",
	);
});

const STICKY_ANCESTORS = [
	"page-wrapper",
	"page-content",
	"page-transition",
	"adm-workspace",
	"adm-workspace__main",
	"seller-shell",
	"seller-main",
	"seller-profile",
	"seller-profile__form",
];

test("兩條常駐列的祖先鏈上不得出現捲動容器", () => {
	const offenders: string[] = [];
	let scanned = 0;
	for (const file of walk("styles", ".css")) {
		const text = css(file);
		for (const rule of text.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
			for (const selector of rule[1].split(",")) {
				const one = selector.trim();
				const hit = STICKY_ANCESTORS.find((name) =>
					new RegExp(`\\.${name}(?![A-Za-z0-9_-])\\s*$`).test(one),
				);
				if (!hit) continue;
				scanned += 1;
				for (const d of rule[2].matchAll(
					/(?:^|;)\s*(overflow(?:-x|-y)?)\s*:\s*([a-z]+)/g,
				)) {
					const [, prop, value] = d;
					if (value === "visible" || value === "clip") continue;
					if (prop === "overflow-x" && value === "hidden") {
						offenders.push(`${file} [${one}] ${prop}: ${value}（改用 clip）`);
						continue;
					}
					offenders.push(`${file} [${one}] ${prop}: ${value}`);
				}
			}
		}
	}
	assert.ok(scanned >= STICKY_ANCESTORS.length, `只掃到 ${scanned} 條祖先規則`);
	assert.deepEqual(
		offenders,
		[],
		`祖先鏈出現捲動容器 ⇒ 情境列／儲存列會靜默不釘：\n  ${offenders.join("\n  ")}`,
	);
});

test("html/body 的 overflow-x 最後一手必須是 clip 而不是 hidden", () => {
	const imports = [
		...cssKeepLines("styles/globals.css").matchAll(/@import\s+"\.\/([^"]+)"/g),
	].map((m) => `styles/${m[1]}`);
	assert.ok(imports.length > 5, "解析不到 globals.css 的 @import 順序");

	const declared: { file: string; value: string }[] = [];
	for (const file of imports) {
		for (const rule of css(file).matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
			const subjects = rule[1].split(",").map((s) => s.trim());
			if (!subjects.some((s) => s === "html" || s === "body")) continue;
			for (const d of rule[2].matchAll(
				/(?:^|;)\s*overflow-x\s*:\s*([a-z]+)/g,
			)) {
				declared.push({ file, value: d[1] });
			}
		}
	}
	assert.ok(
		declared.length > 0,
		"html/body 完全沒有 overflow-x 宣告？判準大概壞了",
	);
	const last = declared[declared.length - 1];
	assert.equal(
		last.value,
		"clip",
		`最後生效的是 ${last.file} 的 overflow-x: ${last.value}；hidden 會讓 body 變捲動容器`,
	);
});
