import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import test from "node:test";

const cssPath = new URL(
	"../styles/components/navigation-final.css",
	import.meta.url,
);
const appToasterPath = new URL(
	"../components/shared/AppToaster.tsx",
	import.meta.url,
);
const mobileBottomNavPath = new URL(
	"../components/shared/MobileBottomNav.tsx",
	import.meta.url,
);
const cartSnackbarPath = new URL(
	"../components/shared/CartSnackbar.tsx",
	import.meta.url,
);
const messagesCssPath = new URL(
	"../styles/features/messages.css",
	import.meta.url,
);
const sellerRecruitmentCssPath = new URL(
	"../styles/features/seller-recruitment-scroll-world.css",
	import.meta.url,
);

const NAV_CLEARANCE_EXPR =
	"bottom: calc( var(--mobile-bottom-nav-height) + var(--mobile-bottom-nav-bottom) );";

function collapseWhitespace(css: string): string {
	return css.replaceAll(/\s+/g, " ");
}

function mediaBlock(css: string, condition: string): string {
	const header = `@media ${condition} {`;
	const start = css.indexOf(header);
	assert.notEqual(
		start,
		-1,
		`navigation-final.css 應有 \`${header}\` 區塊（底部導覽列的斷點）`,
	);
	let depth = 0;
	for (let i = start + header.length - 1; i < css.length; i += 1) {
		if (css[i] === "{") depth += 1;
		else if (css[i] === "}") {
			depth -= 1;
			if (depth === 0) return css.slice(start + header.length, i);
		}
	}
	throw new Error(`\`${header}\` 區塊沒有配對的結尾大括號`);
}

function declaredVar(block: string, name: string): string {
	const match = block.match(new RegExp(`--${name}:\\s*([^;]+);`));
	assert.ok(match, `底部導覽列的斷點區塊內應宣告 --${name}`);
	return match[1].trim();
}

async function expectedMediaCondition(): Promise<string> {
	return `not (min-width: ${await navBreakpointPx()}px)`;
}

async function navBreakpointPx(): Promise<string> {
	const nav = await readFile(mobileBottomNavPath, "utf8");
	const match = nav.match(/max-\[(\d+)px\]:grid/);
	assert.ok(
		match,
		"MobileBottomNav 應以任意 max-width 斷點宣告 grid（本檔由它推導其餘幾處的條件）",
	);
	return match[1];
}

test("CSS 變數區塊與 AppToaster 的停靠斷點，都等於元件宣告的任意 max-width 斷點", async () => {
	const [css, toaster, condition] = await Promise.all([
		readFile(cssPath, "utf8"),
		readFile(appToasterPath, "utf8"),
		expectedMediaCondition(),
	]);

	assert.ok(
		css.includes(`@media ${condition} {`),
		`navigation-final.css 宣告底部導覽列變數的區塊應為 \`@media ${condition}\`（與元件同真同假）`,
	);

	const query = toaster.match(/const MOBILE_DOCK_QUERY\s*=\s*"([^"]+)"/);
	assert.ok(query, "AppToaster 應定義 MOBILE_DOCK_QUERY");
	assert.equal(
		query[1],
		condition,
		`AppToaster 的 MOBILE_DOCK_QUERY 必須與元件斷點同真同假（期望 \`${condition}\`）`,
	);
});

const NAMED_BREAKPOINT_VARIANT = /(?:^|[\s"'`])((?:max-)?(?:sm|md|lg|xl|2xl)):/;

test("CartSnackbar 的響應式分界等於導覽列斷點，不得使用具名斷點", async () => {
	const [raw, px] = await Promise.all([
		readFile(cartSnackbarPath, "utf8"),
		navBreakpointPx(),
	]);
	const source = stripCommentsAndVars(raw);

	assert.match(
		`"left-4 ${"md"}:bottom-6 group"`,
		NAMED_BREAKPOINT_VARIANT,
		"具名斷點掃描器失效（連已知違規的字串都掃不到）",
	);

	const named = [
		...new Set(
			[...source.matchAll(new RegExp(NAMED_BREAKPOINT_VARIANT, "g"))].map(
				(m) => m[1],
			),
		),
	];
	assert.deepEqual(
		named,
		[],
		`CartSnackbar 不得使用具名斷點變體（實際出現 ${named.join(", ")}）：` +
			`它的手機／桌機分界是「導覽列在不在」，只有 ${px}px 這一個數字，` +
			"用 md(768px) 會讓 768–839px 拿到桌機位移、被導覽列蓋住",
	);

	assert.match(
		source,
		new RegExp(`min-\\[${px}px\\]:bottom-6`),
		`CartSnackbar 的桌機底部位移應為 \`min-[${px}px]:bottom-6\`（導覽列消失之後才套用）`,
	);

	const breakpoints = [
		...new Set(
			[...source.matchAll(/(?:max|min)-\[(\d+)px\]:/g)].map((m) => m[1]),
		),
	];
	assert.deepEqual(
		breakpoints,
		[px],
		`CartSnackbar 的所有斷點都應是 ${px}px（實際出現 ${breakpoints.join(", ")}）：` +
			"位置樣式與內容 utility 分家會讓 768–839px 出現「容器是手機的整寬、" +
			"內容卻是桌機的置中」這種各走各的錯位",
	);
});

test("AppToaster 的 mobile dock fallback 與 navigation-final.css 宣告值一致", async () => {
	const [css, toaster, condition] = await Promise.all([
		readFile(cssPath, "utf8"),
		readFile(appToasterPath, "utf8"),
		expectedMediaCondition(),
	]);
	const block = mediaBlock(css, condition);

	const height = declaredVar(block, "mobile-bottom-nav-height");
	const bottom = declaredVar(block, "mobile-bottom-nav-bottom");

	assert.match(
		height,
		/^\d+(\.\d+)?px$/,
		`--mobile-bottom-nav-height 應為單純 px 常數，實際為 ${height}`,
	);
	assert.match(
		bottom,
		/^\d+(\.\d+)?px$/,
		`--mobile-bottom-nav-bottom 應為單純 px 常數，實際為 ${bottom}`,
	);

	for (const [name, value] of [
		["--mobile-bottom-nav-height", height],
		["--mobile-bottom-nav-bottom", bottom],
	] as const) {
		assert.ok(
			!value.includes("env("),
			`${name} 不得使用 env()：元件並未套用 safe-area（bottom-2.5 是固定值），` +
				`寫 env() 會讓淨空在真機上多讓 24px 以上，而模擬器永遠量到 0 測不出來。實際為 ${value}`,
		);
	}

	const offset = toaster.match(
		/const MOBILE_DOCK_BOTTOM_OFFSET\s*=\s*\n?\s*"([^"]+)"/,
	);
	assert.ok(offset, "AppToaster 應定義 MOBILE_DOCK_BOTTOM_OFFSET");

	assert.equal(
		offset[1],
		`calc(var(--mobile-bottom-nav-height, ${height}) + var(--mobile-bottom-nav-bottom, ${bottom}) + 12px)`,
		"AppToaster 的 fallback 值必須與 navigation-final.css 的宣告逐字相同",
	);
});

test("page-content 的淨空與變數宣告在同一個斷點區塊內", async () => {
	const css = await readFile(cssPath, "utf8");
	const block = mediaBlock(css, await expectedMediaCondition());

	assert.match(
		block,
		/body \.page-content \{\s*padding-bottom: calc\(\s*var\(--mobile-bottom-nav-height\) \+\s*var\(--mobile-bottom-nav-bottom\) \+\s*16px\s*\);\s*\}/,
		"body .page-content 的 padding-bottom 應為 calc(高度 + 離底距離 + 16px)，且與變數宣告同區塊",
	);
});

test("聊天附件選單的底部位移引用導覽列變數，且不得再套 safe-area", async () => {
	const css = await readFile(messagesCssPath, "utf8");
	const block = mediaBlock(css, "(max-width: 540px)").replaceAll(
		/\/\*[\s\S]*?\*\//g,
		"",
	);

	assert.ok(
		collapseWhitespace(block).includes(NAV_CLEARANCE_EXPR),
		"messages.css 的 @media (max-width: 540px) .attachment-picker 應以 " +
			"`bottom: calc(var(--mobile-bottom-nav-height) + var(--mobile-bottom-nav-bottom))` " +
			"讓開底部導覽列，不得寫死 px",
	);

	assert.ok(
		!block.includes("env(safe-area"),
		".attachment-picker 的 ≤540px 區塊不得使用 env(safe-area-*)：元件並未套用 safe-area，" +
			"多讓出來的 24px 在瀏覽器模擬環境量不到，只有真機才看得見",
	);

	assert.match(
		block,
		/max-height: calc\([\s\S]*?var\(--mobile-bottom-nav-height\)[\s\S]*?var\(--mobile-bottom-nav-bottom\)[\s\S]*?\);/,
		".attachment-picker 的 max-height 也應扣掉同一組導覽列變數，不得另寫一份數字",
	);
});

test("seller 招募頁的底部淨空引用導覽列變數，且不得再套 safe-area", async () => {
	const css = (await readFile(sellerRecruitmentCssPath, "utf8")).replaceAll(
		/\/\*[\s\S]*?\*\//g,
		"",
	);
	const match = css.match(/--srw-mobile-safe-bottom:\s*([^;]+);/);
	assert.ok(
		match,
		"seller-recruitment-scroll-world.css 應宣告 --srw-mobile-safe-bottom（手機底部淨空）",
	);
	const value = collapseWhitespace(match[1]).trim();

	assert.ok(
		!value.includes("env("),
		"--srw-mobile-safe-bottom 不得使用 env()：元件並未套用 safe-area（bottom-2.5 是固定值），" +
			`多讓出來的間距在瀏覽器模擬環境量不到。實際為 ${value}`,
	);

	for (const name of [
		"--mobile-bottom-nav-height",
		"--mobile-bottom-nav-bottom",
	]) {
		assert.ok(
			value.includes(`var(${name},`),
			`--srw-mobile-safe-bottom 應以 var(${name}, …) 取得導覽列幾何，不得寫死 px。實際為 ${value}`,
		);
	}
});

async function readSourceFiles(): Promise<Array<[string, string]>> {
	const roots = ["styles", "components", "features", "app", "lib"];
	const out: Array<[string, string]> = [];
	async function walk(dir: string): Promise<void> {
		let entries: Awaited<ReturnType<typeof readdir>>;
		try {
			entries = await readdir(new URL(`../${dir}/`, import.meta.url), {
				withFileTypes: true,
			});
		} catch {
			return;
		}
		for (const entry of entries) {
			const path = `${dir}/${entry.name}`;
			if (entry.isDirectory()) {
				if (entry.name === "node_modules" || entry.name === "__tests__")
					continue;
				await walk(path);
			} else if (/\.(css|ts|tsx)$/.test(entry.name)) {
				out.push([
					path,
					await readFile(new URL(`../${path}`, import.meta.url), "utf8"),
				]);
			}
		}
	}
	await Promise.all(roots.map(walk));
	return out;
}

test("全樹的 --mobile-bottom-nav-* fallback 都等於唯一宣告值", async () => {
	const [css, condition] = await Promise.all([
		readFile(cssPath, "utf8"),
		expectedMediaCondition(),
	]);
	const block = mediaBlock(css, condition);
	const declared: Record<string, string> = {
		"--mobile-bottom-nav-height": declaredVar(
			block,
			"mobile-bottom-nav-height",
		),
		"--mobile-bottom-nav-bottom": declaredVar(
			block,
			"mobile-bottom-nav-bottom",
		),
	};

	const offenders: string[] = [];
	let seen = 0;
	for (const [path, source] of await readSourceFiles()) {
		const code = source.replaceAll(/\/\*[\s\S]*?\*\//g, "");
		for (const m of code.matchAll(
			/var\(\s*(--mobile-bottom-nav-(?:height|bottom))\s*,\s*([^)]+?)\s*\)/g,
		)) {
			seen += 1;
			const [, name, fallback] = m;
			if (fallback !== declared[name]) {
				offenders.push(
					`${path}: var(${name}, ${fallback}) ≠ 宣告值 ${declared[name]}`,
				);
			}
		}
	}

	assert.ok(
		seen > 0,
		"掃不到任何 --mobile-bottom-nav-* fallback —— 掃描器壞了，不是 repo 乾淨了",
	);
	assert.deepEqual(
		offenders,
		[],
		"fallback 必須與 navigation-final.css 的宣告值逐字相同，否則就是新的一份漂移常數",
	);
});

const NAV_SCALE_PX = /\b(6[0-9]|7[0-9]|8[0-9]|9[0-9])(\.\d+)?px\b/;

function stripCommentsAndVars(source: string): string {
	return source
		.replaceAll(/\/\*[\s\S]*?\*\//g, "")
		.replaceAll(/^\s*\/\/.*$/gm, "")
		.replaceAll(/var\([^()]*\)/g, "");
}

function joinAdjacentStringLiterals(code: string): string {
	let prev: string;
	let out = code;
	do {
		prev = out;
		out = out.replaceAll(/(["'`])\s*\+\s*\1/g, "");
	} while (out !== prev);
	return out;
}

test("viewport-fixed 元素的底部位移不得寫死導覽列量級的 px", async () => {
	const offenders: string[] = [];
	let fixedBlocksSeen = 0;

	for (const [path, source] of await readSourceFiles()) {
		const code = stripCommentsAndVars(source);

		if (path.endsWith(".css")) {
			for (const match of code.matchAll(/\{[^{}]*\}/g)) {
				const body = match[0];
				if (!/position\s*:\s*fixed/.test(body)) continue;
				fixedBlocksSeen += 1;
				const decl = body.match(
					/(?:^|[\s;{])(bottom|inset-block-end)\s*:\s*([^;}]+)/,
				);
				if (decl && NAV_SCALE_PX.test(decl[2])) {
					const line = code.slice(0, match.index).split("\n").length;
					offenders.push(
						`${path}:~${line}: ${decl[1]}: ${decl[2].trim().replace(/\s+/g, " ")}`,
					);
				}
			}
		} else {
			const joined = joinAdjacentStringLiterals(code);
			for (const strMatch of joined.matchAll(/"([^"]*)"|`([^`]*)`/g)) {
				const cls = strMatch[1] ?? strMatch[2] ?? "";
				if (!/(?:^|\s)fixed(?:\s|$)/.test(cls)) continue;
				fixedBlocksSeen += 1;
				for (const util of cls.matchAll(
					/(?:^|\s)((?:[\w-]+:)*bottom-\[[^\]]*\])/g,
				)) {
					if (NAV_SCALE_PX.test(util[1])) {
						const line = joined.slice(0, strMatch.index).split("\n").length;
						offenders.push(`${path}:~${line}: ${util[1]}`);
					}
				}
			}
		}
	}

	assert.ok(
		fixedBlocksSeen > 10,
		`只掃到 ${fixedBlocksSeen} 個 fixed 元素 —— 掃描器壞了，不是 repo 乾淨了`,
	);

	assert.deepEqual(
		offenders,
		[],
		"viewport-fixed 元素要讓開底部導覽列時，必須寫 " +
			"`calc(var(--mobile-bottom-nav-height, …) + var(--mobile-bottom-nav-bottom, …))`，" +
			"不得自己抄一個 px 數字（那就是下一份漂移常數）",
	);
});

test("已遷 Tailwind 的 .mobile-bottom-nav class 不得再出現於樣式表", async () => {
	const css = await readFile(cssPath, "utf8");

	const withoutComments = css.replaceAll(/\/\*[\s\S]*?\*\//g, "");
	assert.doesNotMatch(
		withoutComments,
		/\.mobile-bottom-nav/,
		"navigation-final.css 不應再有 .mobile-bottom-nav 選擇器（該 class 已不存在於 DOM）",
	);
});

test("底部導覽列的量測不得採信沒有版面的讀數", async () => {
	const source = await readFile(
		new URL("../components/shared/MobileBottomNav.tsx", import.meta.url),
		"utf8",
	);

	assert.match(
		source,
		/if \(el\.offsetWidth === 0 \|\| el\.offsetHeight === 0\) return;/,
		"measure() 必須拒絕零尺寸讀數，而不是把它當成有效量測寫進 state",
	);

	const guard = source.indexOf("el.offsetHeight === 0");
	const commit = source.indexOf("setSlots(next)");
	assert.ok(
		guard !== -1 && commit !== -1 && guard < commit,
		"零尺寸守衛必須擋在 setSlots 之前",
	);
});
