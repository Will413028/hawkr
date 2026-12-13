import assert from "node:assert/strict";
import { test } from "node:test";
import { NextRequest } from "next/server";
import { __setEnvForTest, getEnv } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";
import { isCanonicalHost } from "../lib/seo/canonical-host";
import { compiledMatcher } from "./helpers/middleware-matcher";

process.env.NEXT_PUBLIC_API_BASE_URL = "/api/v1";

const PROD_ORIGIN = "https://example.com";
const PREVIEW_HOST = "hawkr-git-main-example.vercel.app";

function applyLaunchedProdEnv() {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	__setEnvForTest({ ...getEnv(), seoIndexable: true, webOrigin: PROD_ORIGIN });
}

function reset() {
	__setEnvForTest(null);
	__setFlavorForTest(null);
}

test("canonical hosts are the deployment's own origin, its www sibling, and loopback", () => {
	for (const host of [
		"example.com",
		"Example.COM",
		"www.example.com",
		"example.com:443",
		"localhost:3000",
		"127.0.0.1:3000",
		"[::1]:3000",
	]) {
		assert.equal(
			isCanonicalHost(host, PROD_ORIGIN),
			true,
			`${host} must stay indexable`,
		);
	}
});

test("preview and look-alike hosts are not canonical", () => {
	for (const host of [
		PREVIEW_HOST,
		"hawkr-abc123-example.vercel.app",
		"evil-example.com",
		"example.com.attacker.example",
		"web-dev.example.com",
		"",
	]) {
		assert.equal(
			isCanonicalHost(host, PROD_ORIGIN),
			false,
			`${host || "<empty>"} must not be treated as canonical`,
		);
	}
	assert.equal(isCanonicalHost(null, PROD_ORIGIN), false);
});

test("any *.vercel.app host is non-canonical, even when it is the configured web origin", () => {
	const vercelOrigin = "https://hawkr.vercel.app";
	for (const host of [
		"hawkr.vercel.app",
		"www.hawkr.vercel.app",
		PREVIEW_HOST,
	]) {
		assert.equal(
			isCanonicalHost(host, vercelOrigin),
			false,
			`${host} must not be indexable`,
		);
	}
	assert.equal(
		isCanonicalHost("vercel.app.example.com", "https://vercel.app.example.com"),
		true,
	);
});

async function xRobotsTagFor(host: string): Promise<string | null> {
	applyLaunchedProdEnv();
	try {
		const { siteMiddleware } = await import("../middleware");
		const { __resetStorefrontGuardMemoForTest } = await import(
			"../lib/seller/storefront-guard"
		);
		__resetStorefrontGuardMemoForTest();
		const response = await siteMiddleware(
			new NextRequest(`https://${host}/`, { headers: { host } }),
		);
		return response.headers.get("x-robots-tag");
	} finally {
		reset();
	}
}

test("a launched prod build de-indexes the preview host", async () => {
	assert.equal(await xRobotsTagFor(PREVIEW_HOST), "noindex, nofollow");
});

test("a launched prod build leaves the canonical host indexable", async () => {
	assert.equal(await xRobotsTagFor("example.com"), null);
	assert.equal(await xRobotsTagFor("www.example.com"), null);
});

function matcherRegex(): RegExp {
	return compiledMatcher();
}

test("middleware covers every page route, including the ones it never saw before", () => {
	const regex = matcherRegex();
	for (const pathname of [
		"/",
		"/search",
		"/about",
		"/products/123",
		"/login",
		"/sellers/abc",
		"/account/orders",
		"/checkout/confirm",
		"/seller-center/dashboard",
	]) {
		assert.ok(regex.test(pathname), `${pathname} 應納入 middleware`);
	}
});

test("middleware stays off the asset layer and the API proxy", () => {
	const regex = matcherRegex();
	for (const pathname of [
		"/api/v1/public/caches/flush",
		"/api/csp-report",
		"/adm/api/orders/1",
		"/_next/static/chunks/main.js",
		"/_next/image",
		"/_next/data/x/y.json",
		"/brand/logo-mark.svg",
		"/placeholders/a/b.png",
		"/templates/jobs.csv",
		"/robots.txt",
		"/sitemap.xml",
		"/icon.svg",
		"/manifest.webmanifest",
	]) {
		assert.equal(regex.test(pathname), false, `${pathname} 不應進 middleware`);
	}
});

test("a path that only looks like an asset is judged like any other unknown path", () => {
	const regex = matcherRegex();
	for (const pathname of [
		"/favicon.ico",
		"/foo.json",
		"/ads.txt",
		"/x.png",
		"/zzz/products/1.png",
		"/zzz/seller-guide/icon-1leq8f.svg",
		"/-/products/1",
		"/-/seller-guide/other.svg",
		"/account/orders/HK-1.png",
		"/en/account/orders/x.svg",
		"/seller-center/orders/x.json",
	]) {
		assert.ok(regex.test(pathname), `${pathname} 應納入 middleware`);
	}
});

async function middlewareFor(
	pathname: string,
	host: string,
	storeExists: boolean,
) {
	applyLaunchedProdEnv();
	const realFetch = globalThis.fetch;
	globalThis.fetch = (async (input: RequestInfo | URL) => {
		const url = String(input instanceof Request ? input.url : input);
		if (!url.includes("SellerPublicService/GetStore")) {
			return realFetch(input as RequestInfo);
		}
		return storeExists
			? new Response(
					JSON.stringify({ store: { id: "9", storeCode: "2600000001" } }),
					{ status: 200, headers: { "content-type": "application/json" } },
				)
			: new Response(JSON.stringify({ code: "not_found", message: "x" }), {
					status: 404,
					headers: { "content-type": "application/json" },
				});
	}) as typeof fetch;
	try {
		const { siteMiddleware } = await import("../middleware");
		return await siteMiddleware(
			new NextRequest(`https://${host}${pathname}`, { headers: { host } }),
		);
	} finally {
		globalThis.fetch = realFetch;
		reset();
	}
}

test("the storefront 404 still fires, and carries the host verdict", async () => {
	const response = await middlewareFor(
		"/sellers/2600000001/reviews",
		PREVIEW_HOST,
		false,
	);
	assert.equal(response.status, 404);
	assert.equal(response.headers.get("x-robots-tag"), "noindex, nofollow");
});

test("the login bounce still fires for a guarded path on the canonical host", async () => {
	applyLaunchedProdEnv();
	try {
		const { siteMiddleware } = await import("../middleware");
		const host = new URL(PROD_ORIGIN).host;
		const response = await siteMiddleware(
			new NextRequest(`https://${host}/account/orders`, { headers: { host } }),
		);
		assert.equal(response.status, 307);
		const location = new URL(response.headers.get("location") as string);
		assert.equal(location.pathname, "/login");
		assert.equal(location.searchParams.get("role"), "buyer");
		assert.equal(location.searchParams.get("redirect"), "/account/orders");
		assert.equal(response.headers.get("x-robots-tag"), null);
	} finally {
		reset();
	}
});

test("a session cookie passes a guarded path through", async () => {
	applyLaunchedProdEnv();
	try {
		const { siteMiddleware } = await import("../middleware");
		const host = new URL(PROD_ORIGIN).host;
		const response = await siteMiddleware(
			new NextRequest(`https://${host}/account/orders`, {
				headers: { host, cookie: "__Host-hk_session=opaque" },
			}),
		);
		assert.equal(response.headers.get("location"), null);
		assert.equal(response.status, 200);
	} finally {
		reset();
	}
});

test("hidden Agent restore ids are removed before the login bounce", async () => {
	applyLaunchedProdEnv();
	try {
		const { siteMiddleware } = await import("../middleware");
		const host = new URL(PROD_ORIGIN).host;
		const response = await siteMiddleware(
			new NextRequest(
				`https://${host}/account/messages?requestId=req-secret-1&utm_source=internal&requestId=req-secret-2`,
				{ headers: { host } },
			),
		);

		assert.equal(response.status, 307);
		const cleanLocation = new URL(response.headers.get("location") as string);
		assert.equal(cleanLocation.pathname, "/account/messages");
		assert.equal(cleanLocation.searchParams.get("requestId"), null);
		assert.equal(cleanLocation.searchParams.get("utm_source"), "internal");
		assert.doesNotMatch(cleanLocation.href, /req-secret|requestId/);

		const loginResponse = await siteMiddleware(
			new NextRequest(cleanLocation, { headers: { host } }),
		);
		assert.equal(loginResponse.status, 307);
		const loginLocation = new URL(
			loginResponse.headers.get("location") as string,
		);
		assert.equal(loginLocation.pathname, "/login");
		assert.equal(
			loginLocation.searchParams.get("redirect"),
			"/account/messages?utm_source=internal",
		);
		assert.doesNotMatch(loginLocation.href, /req-secret|requestId/);
	} finally {
		reset();
	}
});

test("the retired custom dev host is an ordinary host, not loopback", () => {
	assert.equal(isCanonicalHost("web.localhost", PROD_ORIGIN), false);
	assert.equal(isCanonicalHost("web.localhost:3000", PROD_ORIGIN), false);
});
