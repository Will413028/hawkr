import assert from "node:assert/strict";
import test from "node:test";
import { NextRequest } from "next/server";
import createIntlMiddleware from "next-intl/middleware";
import { routing } from "../i18n/routing";
import { routingPathname } from "../lib/intl/paths";

const intl = createIntlMiddleware(routing);

function rewriteTarget(path: string): string {
	const request = new NextRequest(`http://localhost:3000${path}`, {
		headers: { host: "localhost:3000" },
	});
	const rewrite = intl(request).headers.get("x-middleware-rewrite");
	const pathname = new URL(rewrite ?? request.url).pathname;
	const routed = routingPathname(pathname);
	assert.ok(routed, `next-intl produced invalid pathname ${pathname}`);
	return routed;
}

function expectedTarget(path: string): string {
	const routed = routingPathname(path);
	assert.ok(routed, `routingPathname rejected ${path}`);
	if (/^\/(?:en)(?:\/|$)/.test(routed)) return routed;
	return routed === "/" ? "/zh-TW" : `/zh-TW${routed}`;
}

test("routingPathname is the path next-intl rewrites: unprefixed (default locale) and prefixed requests", () => {
	for (const path of [
		"/about",
		"/%61bout",
		"/products/%31%32%33",
		"//about",
		"///market///products",
		"/a%2Fb",
		"/a%252Fb",
		"/a%5Cb",
		"/%E7%B4%84",
		"/ja/%E7%B4%84",
		"/en/about",
		"/%65n/about",
		"//en//about",
		"/en/products/1",
		"/account/orders/%44F-1",
	]) {
		const expected = expectedTarget(path);
		assert.equal(rewriteTarget(path), expected, path);
	}
});
