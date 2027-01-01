import assert from "node:assert/strict";
import { test } from "node:test";
import { PHASE_PRODUCTION_BUILD } from "next/constants";
import { buildRobots } from "../app/robots";
import { __setEnvForTest, getEnv } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";

process.env.WORKSPACE_ORIGIN = "https://workspace.example.com";
process.env.APP_VERSION = "0a1b2c3d4";

process.env.NEXT_PUBLIC_WEB_ORIGIN = "https://example.com";

function reset() {
	__setEnvForTest(null);
	__setFlavorForTest(null);
}

interface HeaderRule {
	source: string;
	headers: Array<{ key: string; value: string }>;
}

async function xRobotsTagFor(indexable: boolean) {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	__setEnvForTest({ ...getEnv(), seoIndexable: indexable });
	try {
		const config = await import(`../next.config.ts?seoIndexable=${indexable}`);
		const rules = (await config
			.default(PHASE_PRODUCTION_BUILD)
			.headers?.()) as HeaderRule[];
		const security = rules.findLast(
			(rule) =>
				rule.source === "/(.*)" &&
				rule.headers.some(
					(header) => header.key.toLowerCase() === "referrer-policy",
				),
		);
		assert.equal(security?.source, "/(.*)");
		return security?.headers.find(
			(header) => header.key.toLowerCase() === "x-robots-tag",
		);
	} finally {
		reset();
	}
}

test("gate closed blocks all crawling (non-prod, or un-launched prod)", () => {
	const r = buildRobots(false);
	assert.deepEqual(r.rules, { userAgent: "*", disallow: "/" });
	assert.equal(r.sitemap, undefined);
});

test("gate open allows all but /api and points at the sitemap", () => {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	const r = buildRobots(true);
	assert.deepEqual(r.rules, {
		userAgent: "*",
		allow: "/",
		disallow: ["/api/", "/adm", "/sentinel"],
	});
	assert.equal(r.sitemap, "https://example.com/sitemap.xml");
	assert.equal(r.host, "https://example.com");
	reset();
});

test("a closed gate also de-indexes over HTTP, where robots.txt can be overridden", async () => {
	const noindex = await xRobotsTagFor(false);
	assert.match(noindex?.value ?? "", /noindex/);
	assert.match(noindex?.value ?? "", /nofollow/);
});

test("an indexable deployment does not de-index itself", async () => {
	assert.equal(await xRobotsTagFor(true), undefined);
});
