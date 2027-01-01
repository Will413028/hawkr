import assert from "node:assert/strict";
import { test } from "node:test";
import { NextRequest } from "next/server";
import { GET as authGET } from "../app/api/auth/[...path]/route";
import { POST as connectPOST } from "../app/api/connect/[...path]/route";
import {
	authProxyTarget,
	connectProxyTarget,
	isLocalApiProxyEnabled,
} from "../lib/api/local-proxy";

test("same-origin API proxy is limited to development and explicit Playwright builds", () => {
	assert.equal(
		isLocalApiProxyEnabled("http://localhost:3000/api/connect/test", {
			NODE_ENV: "development",
		}),
		true,
	);
	assert.equal(
		isLocalApiProxyEnabled("http://localhost:3213/api/connect/test", {
			NODE_ENV: "production",
		}),
		false,
	);
	assert.equal(
		isLocalApiProxyEnabled("http://localhost:3213/api/connect/test", {
			NODE_ENV: "test",
			PLAYWRIGHT_E2E_API_PROXY: "1",
		}),
		false,
	);
	assert.equal(
		isLocalApiProxyEnabled("http://localhost:3213/api/connect/test", {
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "1",
		}),
		true,
	);
	assert.equal(
		isLocalApiProxyEnabled("http://127.0.0.1:3213/api/connect/test", {
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "1",
		}),
		true,
	);
	assert.equal(
		isLocalApiProxyEnabled("http://[::1]:3213/api/connect/test", {
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "1",
		}),
		true,
	);
	assert.equal(
		isLocalApiProxyEnabled("https://example.com/api/connect/test", {
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "1",
		}),
		false,
	);
	assert.equal(
		isLocalApiProxyEnabled("not a URL", {
			NODE_ENV: "production",
			PLAYWRIGHT_E2E_API_PROXY: "1",
		}),
		false,
	);
});

test("Connect proxy targets the API origin", () => {
	assert.equal(
		connectProxyTarget(
			"http://localhost:3213/api/connect/hawkr.content.v1alpha1.ContentPublicService/ListLiveBanners?connect=v1&encoding=json&message=%7B%7D",
			"https://gateway.example",
		),
		"https://gateway.example/hawkr.content.v1alpha1.ContentPublicService/ListLiveBanners?connect=v1&encoding=json&message=%7B%7D",
	);
	assert.equal(
		connectProxyTarget(
			"http://localhost:3213/api/connect/hawkr.content.v1alpha1.ContentPublicService/CheckAppVersion",
			"https://gateway.example/",
		),
		"https://gateway.example/hawkr.content.v1alpha1.ContentPublicService/CheckAppVersion",
	);
});

test("Connect proxy forwards the credentials and every Set-Cookie", async () => {
	const originalFetch = globalThis.fetch;
	const originalNodeEnv = process.env.NODE_ENV;
	const originalProxyFlag = process.env.PLAYWRIGHT_E2E_API_PROXY;
	const originalApiBase = process.env.API_BASE_URL;
	process.env.NODE_ENV = "production";
	process.env.PLAYWRIGHT_E2E_API_PROXY = "1";
	process.env.API_BASE_URL = "https://monolith.example";
	try {
		globalThis.fetch = (async (input, init) => {
			assert.equal(
				String(input),
				"https://monolith.example/hawkr.identity.v1alpha1.IdentityAppService/GetSession",
			);
			const forwarded = new Headers(init?.headers);
			assert.equal(forwarded.get("cookie"), "__Host-hk_session=session-token");
			const headers = new Headers({ "content-type": "application/json" });
			headers.append("set-cookie", "a=1; Path=/; HttpOnly");
			headers.append("set-cookie", "b=2; Path=/; HttpOnly; SameSite=Lax");
			return new Response("{}", { status: 200, headers });
		}) as typeof fetch;

		const response = await connectPOST(
			new NextRequest(
				"http://localhost:3213/api/connect/hawkr.identity.v1alpha1.IdentityAppService/GetSession",
				{
					method: "POST",
					headers: {
						"content-type": "application/json",
						cookie: "__Host-hk_session=session-token",
					},
					body: "{}",
				},
			),
		);

		assert.equal(response.status, 200);
		assert.deepEqual(response.headers.getSetCookie(), [
			"a=1; Path=/; HttpOnly",
			"b=2; Path=/; HttpOnly; SameSite=Lax",
		]);
	} finally {
		globalThis.fetch = originalFetch;
		if (originalNodeEnv === undefined) delete process.env.NODE_ENV;
		else process.env.NODE_ENV = originalNodeEnv;
		if (originalProxyFlag === undefined) {
			delete process.env.PLAYWRIGHT_E2E_API_PROXY;
		} else {
			process.env.PLAYWRIGHT_E2E_API_PROXY = originalProxyFlag;
		}
		if (originalApiBase === undefined) delete process.env.API_BASE_URL;
		else process.env.API_BASE_URL = originalApiBase;
	}
});

async function withLocalProxy(run: () => Promise<void>): Promise<void> {
	const originalFetch = globalThis.fetch;
	const originalNodeEnv = process.env.NODE_ENV;
	const originalProxyFlag = process.env.PLAYWRIGHT_E2E_API_PROXY;
	const originalApiBase = process.env.API_BASE_URL;
	process.env.NODE_ENV = "production";
	process.env.PLAYWRIGHT_E2E_API_PROXY = "1";
	process.env.API_BASE_URL = "https://monolith.example";
	try {
		await run();
	} finally {
		globalThis.fetch = originalFetch;
		if (originalNodeEnv === undefined) delete process.env.NODE_ENV;
		else process.env.NODE_ENV = originalNodeEnv;
		if (originalProxyFlag === undefined) {
			delete process.env.PLAYWRIGHT_E2E_API_PROXY;
		} else {
			process.env.PLAYWRIGHT_E2E_API_PROXY = originalProxyFlag;
		}
		if (originalApiBase === undefined) delete process.env.API_BASE_URL;
		else process.env.API_BASE_URL = originalApiBase;
	}
}

function loginRedirect(): Response {
	const headers = new Headers({
		location: "https://accounts.google.com/o/oauth2/v2/auth?x=1",
	});
	headers.append("set-cookie", "__Host-hk_login=a; Path=/; Secure; HttpOnly");
	headers.append("set-cookie", "__Host-hk_session=b; Path=/; Secure; HttpOnly");
	return new Response(null, { status: 302, headers });
}

function assertRedirectPassedThrough(response: Response): void {
	assert.equal(response.status, 302);
	assert.equal(
		response.headers.get("location"),
		"https://accounts.google.com/o/oauth2/v2/auth?x=1",
	);
	assert.deepEqual(response.headers.getSetCookie(), [
		"__Host-hk_login=a; Path=/; Secure; HttpOnly",
		"__Host-hk_session=b; Path=/; Secure; HttpOnly",
	]);
}

test("auth proxy hands the monolith's 302 and every Set-Cookie to the browser unchanged", async () => {
	assert.equal(
		authProxyTarget(
			"http://localhost:3213/api/auth/google/start?return_to=%2Flogin",
			"https://monolith.example",
		),
		"https://monolith.example/api/auth/google/start?return_to=%2Flogin",
	);
	await withLocalProxy(async () => {
		let seenInit: RequestInit | undefined;
		globalThis.fetch = (async (input, init) => {
			assert.equal(
				String(input),
				"https://monolith.example/api/auth/google/start?return_to=%2Flogin",
			);
			seenInit = init;
			return loginRedirect();
		}) as typeof fetch;

		const response = await authGET(
			new NextRequest(
				"http://localhost:3213/api/auth/google/start?return_to=%2Flogin",
				{ headers: { cookie: "__Host-hk_login=prev" } },
			),
		);

		assert.equal(seenInit?.redirect, "manual", "the proxy must not follow it");
		assert.equal(
			new Headers(seenInit?.headers).get("cookie"),
			"__Host-hk_login=prev",
		);
		assertRedirectPassedThrough(response);
	});
});

test("auth proxy is closed outside local development and Playwright", async () => {
	const originalNodeEnv = process.env.NODE_ENV;
	process.env.NODE_ENV = "production";
	try {
		const response = await authGET(
			new NextRequest("https://www.example.com/api/auth/google/start"),
		);
		assert.equal(response.status, 404);
	} finally {
		if (originalNodeEnv === undefined) delete process.env.NODE_ENV;
		else process.env.NODE_ENV = originalNodeEnv;
	}
});

test("Connect proxy does not follow a 3xx either", async () => {
	await withLocalProxy(async () => {
		let seenInit: RequestInit | undefined;
		globalThis.fetch = (async (_input, init) => {
			seenInit = init;
			return loginRedirect();
		}) as typeof fetch;
		const response = await connectPOST(
			new NextRequest(
				"http://localhost:3213/api/connect/hawkr.identity.v1alpha1.IdentityAppService/SignOut",
				{ method: "POST", body: "{}" },
			),
		);
		assert.equal(seenInit?.redirect, "manual");
		assertRedirectPassedThrough(response);
	});
});
