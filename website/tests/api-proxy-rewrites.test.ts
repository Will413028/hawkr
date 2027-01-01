import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import test from "node:test";
import {
	apiProxyRewrites,
	authProxyTarget,
	connectProxyTarget,
	filesProxyTarget,
	isLocalApiProxyBuild,
} from "../lib/api/local-proxy";

const MONOLITH = "https://api.example.org";

test("the rewrites forward the three browser prefixes to the monolith", () => {
	assert.deepEqual(
		apiProxyRewrites({ NODE_ENV: "production", API_BASE_URL: MONOLITH }),
		[
			{
				source: "/api/connect/:path*",
				destination: "https://api.example.org/:path*",
			},
			{
				source: "/api/auth/:path*",
				destination: "https://api.example.org/api/auth/:path*",
			},
			{
				source: "/api/files/:path*",
				destination: "https://api.example.org/api/files/:path*",
			},
		],
	);
});

test("the rewrites accept a trailing slash of API_BASE_URL", () => {
	const rewrites = apiProxyRewrites({
		NODE_ENV: "production",
		API_BASE_URL: "http://127.0.0.1:9/",
	});
	assert.deepEqual(
		rewrites.map((r) => r.destination),
		[
			"http://127.0.0.1:9/:path*",
			"http://127.0.0.1:9/api/auth/:path*",
			"http://127.0.0.1:9/api/files/:path*",
		],
	);
});

test("an API_BASE_URL with a path fails both the rewrites and the route targets", () => {
	for (const bad of [
		"https://api.example.org/api/v1",
		"https://api.example.org/edge",
	]) {
		const reason =
			/API_BASE_URL must be a credential-free http\(s\) origin without path/;
		assert.throws(
			() => apiProxyRewrites({ NODE_ENV: "production", API_BASE_URL: bad }),
			reason,
		);
		assert.throws(
			() => connectProxyTarget("http://localhost:3000/api/connect/x", bad),
			reason,
		);
	}
});

test("the Connect proxy sends a path-only request to the configured origin", () => {
	assert.equal(
		connectProxyTarget(
			"http://localhost:3000/api/connect//evil.example/x",
			"https://api.example.org",
		),
		"https://api.example.org//evil.example/x",
	);
});

test("a rewrite destination and the route handler target agree for every prefix", () => {
	const env = {
		NODE_ENV: "production",
		API_BASE_URL: "http://127.0.0.1:9",
	};
	const requests = [
		["/api/connect/hawkr.v1.Svc/Method", connectProxyTarget],
		["/api/auth/google/start", authProxyTarget],
		["/api/files/secure_uploads/x/chunks/0", filesProxyTarget],
		["/api/files/seller/kyc/3", filesProxyTarget],
	] as const;
	for (const [path, target] of requests) {
		const rewrite = apiProxyRewrites(env).find((r) =>
			path.startsWith(r.source.replace("/:path*", "/")),
		);
		assert.ok(rewrite, path);
		const rest = path.slice(rewrite.source.replace("/:path*", "").length);
		assert.equal(
			rewrite.destination.replace("/:path*", rest),
			target(`http://localhost:3000${path}`, env.API_BASE_URL),
			path,
		);
	}
});

test("the rewrites are off exactly where the local route handlers are the proxy", () => {
	assert.equal(isLocalApiProxyBuild({ NODE_ENV: "development" }), true);
	assert.equal(
		isLocalApiProxyBuild({
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "1",
		}),
		true,
	);
	assert.equal(isLocalApiProxyBuild({ NODE_ENV: "production" }), false);
	assert.equal(
		isLocalApiProxyBuild({
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "0",
		}),
		false,
	);
	assert.deepEqual(apiProxyRewrites({ NODE_ENV: "development" }), []);
	assert.deepEqual(
		apiProxyRewrites({
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "1",
			API_BASE_URL: "http://127.0.0.1:9",
		}),
		[],
	);
});

test("an enabled build without a valid absolute API_BASE_URL fails", () => {
	for (const bad of [
		undefined,
		"",
		"  ",
		"/api/connect",
		"api.example.org",
		"ftp://x",
	]) {
		assert.throws(
			() => apiProxyRewrites({ NODE_ENV: "production", API_BASE_URL: bad }),
			/API_BASE_URL must be (an absolute|a credential-free) http\(s\) origin/,
			String(bad),
		);
	}
});

test("/api/v1 is not a rewrite", () => {
	const sources = apiProxyRewrites({
		NODE_ENV: "production",
		API_BASE_URL: MONOLITH,
	}).map((r) => r.source);
	assert.ok(!sources.some((source) => source.startsWith("/api/v1")));
	assert.equal(existsSync(new URL("../app/api/v1", import.meta.url)), false);
});
