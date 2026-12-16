import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const pagePath = new URL("../app/[locale]/(public)/page.tsx", import.meta.url);
const homePagePath = new URL("../features/home/HomePage.tsx", import.meta.url);
const homeBlocksComponentPath = new URL(
	"../features/home/components/HomeBlocks.tsx",
	import.meta.url,
);
const bootstrapServerPath = new URL(
	"../lib/api/home-bootstrap.server.ts",
	import.meta.url,
);
const homeBlocksPath = new URL(
	"../lib/discovery/home-blocks.ts",
	import.meta.url,
);
const envConfigPath = new URL("../lib/config/env.ts", import.meta.url);

test("home failures and partial responses never become bootstrap cache data", async () => {
	const [page, homePage, bootstrap] = await Promise.all([
		readFile(pagePath, "utf8"),
		readFile(homePagePath, "utf8"),
		readFile(bootstrapServerPath, "utf8"),
	]);

	assert.doesNotMatch(page, /EMPTY_HOME_BOOTSTRAP|prerenderSafe/);
	assert.doesNotMatch(
		bootstrap,
		/EMPTY_HOME_BOOTSTRAP|cacheFillFailed|cacheFillPartial/,
	);
	assert.doesNotMatch(homePage, /useQuery|initialData/);
	assert.match(bootstrap, /if \(response\.partial\)\s*\{\s*throw new Error/);
	assert.match(bootstrap, /await connection\(\)[\s\S]*?readCachedHomeBlocks\(/);
	assert.match(bootstrap, /catch\s*\{[\s\S]*?readFreshHomeBlocks\(/);
});

test("home server sections use independent reads so one rejection cannot hide siblings", async () => {
	const [blocks, bootstrap] = await Promise.all([
		readFile(homeBlocksComponentPath, "utf8"),
		readFile(bootstrapServerPath, "utf8"),
	]);

	assert.match(blocks, /HomeSellersSection/);
	assert.match(blocks, /HomePostsSection/);
	assert.match(blocks, /HomeCollectionSection/);
	assert.match(
		blocks,
		/<HomeSectionErrorBoundary key=\{key\}>[\s\S]*?<Suspense/,
	);
	assert.doesNotMatch(bootstrap, /Promise\.all\(/);
});

test("each home upstream uses a timeout shorter than the caller budget", async () => {
	const [bootstrap, config] = await Promise.all([
		readFile(bootstrapServerPath, "utf8"),
		readFile(envConfigPath, "utf8"),
	]);

	assert.match(bootstrap, /HOME_SECTION_TIMEOUT_MS\s*=\s*4_000/);
	assert.match(
		bootstrap,
		/AbortSignal\.timeout\([\s\S]*?Math\.min\(HOME_SECTION_TIMEOUT_MS, getEnv\(\)\.apiTimeoutMs\)/,
	);
	assert.match(config, /prod:\s*15_000/);
});

test("home JSON-LD budget was retired", async () => {
	const config = await readFile(envConfigPath, "utf8");
	assert.doesNotMatch(
		config,
		/HOME_BOOTSTRAP_BUDGET|homeBootstrapBudget|homeSnapshotDeadlineMs/,
	);
});

test("home category links carry category IDs and locale", async () => {
	const [nav, helpers] = await Promise.all([
		readFile(
			new URL(
				"../features/home/components/HomeCompactCategoryNav.tsx",
				import.meta.url,
			),
			"utf8",
		),
		readFile(homeBlocksPath, "utf8"),
	]);

	assert.match(nav, /homeCategoryHref\(String\(category\.id\), locale\)/);
	assert.match(helpers, /categories=\$\{encodeURIComponent\(categoryId\)\}/);
	assert.match(helpers, /localizeHref\([\s\S]*?locale/);
});
