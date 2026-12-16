import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import test from "node:test";
import { devOverlaysEnabled } from "../lib/config/env";

const repoFile = (path: string) => new URL(`../${path}`, import.meta.url);

test("開關真值表：只有 development 且未被關掉時才開", () => {
	assert.equal(devOverlaysEnabled("development", undefined), true);
	assert.equal(devOverlaysEnabled("development", ""), true);

	assert.equal(devOverlaysEnabled("development", "off"), false);

	assert.equal(devOverlaysEnabled("production", undefined), false);
	assert.equal(devOverlaysEnabled("production", "off"), false);
	assert.equal(devOverlaysEnabled("test", undefined), false);
});

const JSX_DEV_GATE = /NODE_ENV\s*===\s*"development"\s*&&\s*\(?\s*</;

async function readSourceFiles(): Promise<Array<[string, string]>> {
	const roots = ["app", "components", "features"];
	const out: Array<[string, string]> = [];
	async function walk(dir: string): Promise<void> {
		let entries: Awaited<ReturnType<typeof readdir>>;
		try {
			entries = await readdir(repoFile(`${dir}/`), { withFileTypes: true });
		} catch {
			return;
		}
		for (const entry of entries) {
			const path = `${dir}/${entry.name}`;
			if (entry.isDirectory()) {
				if (entry.name === "node_modules" || entry.name === "__tests__")
					continue;
				await walk(path);
				continue;
			}
			if (!/\.tsx?$/.test(entry.name)) continue;
			out.push([path, await readFile(repoFile(path), "utf8")]);
		}
	}
	await Promise.all(roots.map(walk));
	return out;
}

test("dev-only 元件的掛載條件一律走 DEV_OVERLAYS_ENABLED，不得各自寫 NODE_ENV", async () => {
	assert.match(
		`{process.env.${"NODE_ENV"} === "development" && (<Foo />)}`,
		JSX_DEV_GATE,
		"掃描器失效（連已知違規的寫法都掃不到）",
	);

	const files = await readSourceFiles();
	assert.ok(files.length > 50, `只掃到 ${files.length} 個檔 —— 掃描器壞了`);

	const offenders = files
		.filter(([, source]) =>
			JSX_DEV_GATE.test(
				source
					.replaceAll(/\/\*[\s\S]*?\*\//g, "")
					.replaceAll(/^\s*\/\/.*$/gm, ""),
			),
		)
		.map(([path]) => path);

	assert.deepEqual(
		offenders,
		[],
		"dev-only 浮動元件的掛載條件必須用 lib/config/env.ts 的 DEV_OVERLAYS_ENABLED：" +
			"各自寫 NODE_ENV 的話，本機 E2E 沒辦法一次把它們全關掉，" +
			"就會再一次量到與 CI 不同的 DOM（web#425）",
	);
});

test("兩個已知掛載點確實引用共用開關", async () => {
	for (const path of [
		"components/shared/RootDocument.tsx",
		"components/shared/AppProviders.tsx",
	]) {
		const source = await readFile(repoFile(path), "utf8");
		assert.match(
			source,
			/import \{ DEV_OVERLAYS_ENABLED \} from "@\/lib\/config\/env"/,
			`${path} 應從 lib/config/env 匯入 DEV_OVERLAYS_ENABLED`,
		);
		assert.match(
			source,
			/\{DEV_OVERLAYS_ENABLED &&/,
			`${path} 的 dev-only 元件應以 DEV_OVERLAYS_ENABLED 作為掛載條件`,
		);
	}
});

test("Playwright 的 webServer 會把 dev 浮動工具關掉", async () => {
	const config = await readFile(repoFile("playwright.config.ts"), "utf8");
	assert.match(
		config.replaceAll(/^\s*\/\/.*$/gm, ""),
		/NEXT_PUBLIC_DEV_OVERLAYS:\s*"off"/,
		"playwright.config.ts 的 webServer.env 必須設 NEXT_PUBLIC_DEV_OVERLAYS=off，" +
			"否則本機 next dev 會多渲染兩顆浮動鈕，量到的 DOM 與 CI 不同",
	);
});

test("devtools 停靠樣式依賴的 class 名，在安裝的套件裡仍然存在", async () => {
	const css = await readFile(
		repoFile("styles/features/feed-components.css"),
		"utf8",
	);
	assert.match(
		css,
		/body \.tsqd-open-btn-container \{/,
		"feed-components.css 應以 `body .tsqd-open-btn-container` 覆寫 devtools 開關鈕的位置",
	);

	const require = createRequire(import.meta.url);
	const core = createRequire(require.resolve("@tanstack/react-query-devtools"));
	const entry = core.resolve("@tanstack/query-devtools");
	const buildDir = path.dirname(entry);
	const chunks = (await readdir(buildDir)).filter((name) =>
		name.endsWith(path.extname(entry)),
	);
	const bundle = (
		await Promise.all(
			chunks.map((name) => readFile(path.join(buildDir, name), "utf8")),
		)
	).join("\n");
	assert.ok(
		bundle.includes("tsqd-open-btn-container"),
		"@tanstack/react-query-devtools 的產物裡找不到 `tsqd-open-btn-container` —— " +
			"套件大概改了 class 名，feed-components.css 的手機停靠覆寫已經失效，" +
			"開關鈕會跑回右下角壓住底部導覽列第 5 格（web#425）",
	);
});

test("手機停靠帶讓開底部導覽列，且引用導覽列變數而非抄數字", async () => {
	const css = await readFile(
		repoFile("styles/features/feed-components.css"),
		"utf8",
	);
	const nav = await readFile(
		repoFile("components/shared/MobileBottomNav.tsx"),
		"utf8",
	);
	const breakpoint = nav.match(/max-\[(\d+)px\]:grid/);
	assert.ok(breakpoint, "MobileBottomNav 應以任意 max-width 斷點宣告 grid");

	assert.ok(
		css.includes(`@media not (min-width: ${breakpoint[1]}px) {`),
		`feed-components.css 的 dev 停靠帶應在 \`@media not (min-width: ${breakpoint[1]}px)\` 內` +
			"（與 MobileBottomNav 同真同假）",
	);

	const dock = css.match(/--hk-dev-dock-bottom:\s*([^;]+);/);
	assert.ok(dock, "應宣告 --hk-dev-dock-bottom（dev 停靠帶的下緣）");
	for (const name of [
		"--mobile-bottom-nav-height",
		"--mobile-bottom-nav-bottom",
	]) {
		assert.ok(
			dock[1].includes(`var(${name},`),
			`--hk-dev-dock-bottom 必須以 var(${name}, …) 取得導覽列幾何，不得寫死 px。` +
				`實際為 ${dock[1].replaceAll(/\s+/g, " ").trim()}`,
		);
	}
});
