import assert from "node:assert/strict";
import test from "node:test";
import { getPathMatch } from "next/dist/shared/lib/router/utils/path-match";
import { NextRequest } from "next/server";
import {
	assertWorkspaceConfigured,
	servesWorkspace,
	workspaceHostRewrites,
} from "../lib/config/workspace-host";
import { connectBaseUrl } from "../lib/connect/transport";
import { siteMiddleware } from "../middleware";

process.env.NEXT_PUBLIC_API_BASE_URL = "https://web-dev.example.com";

const ORIGIN = "https://workspace.example";

async function statusFor(host: string, path: string): Promise<number> {
	const response = await siteMiddleware(
		new NextRequest(`https://${host}${path}`, { headers: { host } }),
	);
	return response.status;
}

async function withWorkspace(run: () => Promise<void>): Promise<void> {
	process.env.WORKSPACE_ORIGIN = ORIGIN;
	try {
		await run();
	} finally {
		delete process.env.WORKSPACE_ORIGIN;
	}
}

test("預覽與公開網域的 /adm 是 404，工作區網域只有 /adm", async () => {
	await withWorkspace(async () => {
		for (const host of ["www.example", "preview-abc.vercel.app"]) {
			for (const path of [
				"/adm/0196a2b0-0000-7000-8000-000000000001/products",
				"/%61dm/1/products",
				"//adm/0196a2b0-0000-7000-8000-000000000001/products",
				"/adm/%ZZ",
			]) {
				assert.equal(await statusFor(host, path), 404, `${host}${path}`);
			}
		}
		assert.notEqual(
			await statusFor(
				"workspace.example",
				"/adm/0196a2b0-0000-7000-8000-000000000001/products",
			),
			404,
		);
		for (const path of ["/", "/login", "/seller-center/dashboard"]) {
			assert.equal(await statusFor("workspace.example", path), 404, path);
		}
	});
});

test("網域未設定時，正式環境不提供工作區", () => {
	assert.equal(
		servesWorkspace("workspace.example", { NODE_ENV: "production" }),
		false,
	);
	assert.equal(
		servesWorkspace("localhost:3000", { NODE_ENV: "development" }),
		true,
	);
});

test("正式版建置沒設定工作區網域就失敗", () => {
	assert.throws(
		() => assertWorkspaceConfigured("prod", {}),
		/WORKSPACE_ORIGIN/,
	);
	assert.doesNotThrow(() =>
		assertWorkspaceConfigured("prod", { WORKSPACE_ORIGIN: ORIGIN }),
	);
	assert.doesNotThrow(() => assertWorkspaceConfigured("dev", {}));
});

test("工作區網域的 /api 只放行 CSP 回報與 Connect 的 Public 服務", () => {
	const [rewrite] = workspaceHostRewrites({ WORKSPACE_ORIGIN: ORIGIN });
	assert.ok(rewrite);
	assert.deepEqual(rewrite.has, [
		{ type: "host", value: "workspace\\.example" },
	]);
	const denied = getPathMatch(rewrite.source);
	for (const path of [
		"/api/auth/get-session",
		"/api/connect/users/me",
		"/api/files/x",
		"/api/connect/hawkr.seller.v1alpha1.SellerAppService/UpdateMyStore",
	]) {
		assert.notEqual(denied(path), false, path);
	}
	for (const path of [
		"/api/csp-report",
		"/api/connect/hawkr.catalog.v1alpha1.CatalogPublicService/ListCategories",
	]) {
		assert.equal(denied(path), false, path);
	}
	assert.deepEqual(workspaceHostRewrites({}), []);
});

test("工作區頁面的公開讀取走同源 /api/connect", () => {
	const original = globalThis.location;
	Object.defineProperty(globalThis, "location", {
		configurable: true,
		value: { pathname: "/adm/0196a2b0-0000-7000-8000-000000000001/products" },
	});
	try {
		assert.equal(connectBaseUrl(true), "/api/connect");
	} finally {
		Object.defineProperty(globalThis, "location", {
			configurable: true,
			value: original,
		});
	}
});
