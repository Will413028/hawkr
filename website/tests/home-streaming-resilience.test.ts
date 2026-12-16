import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const homePagePath = new URL("../features/home/HomePage.tsx", import.meta.url);
const mobileBottomNavPath = new URL(
	"../components/shared/MobileBottomNav.tsx",
	import.meta.url,
);

test("homepage data cannot reopen a server-streaming blank state", async () => {
	const [source, blocks] = await Promise.all([
		readFile(homePagePath, "utf8"),
		readFile(
			new URL("../features/home/components/HomeBlocks.tsx", import.meta.url),
			"utf8",
		),
	]);

	assert.doesNotMatch(source, /^"use client";/);
	assert.match(source, /<HomeBlocks locale=\{locale\} \/>/);
	assert.match(source, /<Suspense fallback=\{<HomeSkeleton \/>\}>/);
	assert.match(source, /<HomeSectionErrorBoundary terminalOnError>/);
	assert.match(blocks, /const response = await readHomeBlocks\(locale\)/);
	assert.match(blocks, /blocks\.map\(\(block\)/);
	assert.match(blocks, /homeItemListProductIds\(blocks\)/);
	assert.doesNotMatch(
		source + blocks,
		/EMPTY_HOME_BOOTSTRAP|homeBootstrapCacheSeed|useQuery/,
	);
});

test("homepage leaves pending content to the single initial loader", async () => {
	const homeSource = await readFile(homePagePath, "utf8");

	assert.equal(homeSource.match(/<HomeSkeleton \/>/g)?.length, 2);
	assert.doesNotMatch(homeSource, /HomeContentFallback|HomeShelfSkeleton/);
	assert.doesNotMatch(homeSource, /aria-label="首頁內容載入中"/);
});

test("mobile market tab bypasses the legacy redirect", async () => {
	const source = await readFile(mobileBottomNavPath, "utf8");

	assert.match(
		source,
		/\{ label: "市集", href: "\/market\/products", icon: "market" \}/,
	);
	assert.doesNotMatch(
		source,
		/\{ label: "市集", href: "\/market", icon: "market" \}/,
	);
});
