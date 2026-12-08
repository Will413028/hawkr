import assert from "node:assert/strict";
import { createRequire } from "node:module";
import test, { afterEach, beforeEach, mock } from "node:test";
import { NextRequest } from "next/server";
import { adminSession } from "../src/lib/session";

let adminToken: string | null = "qa-admin-session-token";
beforeEach(() => {
	adminToken = "qa-admin-session-token";
	mock.method(adminSession, "token", async () => adminToken);
});
afterEach(() => {
	mock.restoreAll();
});

const WEB_ORIGIN = "https://web-dev.example.com";
process.env.WEB_ORIGIN = WEB_ORIGIN;

async function loadRoute() {
	return (await import("../src/app/api/admin/delegated-operations/route")).POST;
}

const realFetch = globalThis.fetch;

const admOrigin = "http://localhost:3001";
const admHost = "localhost:3001";
const storeId = "store-123";
const reasonCode = "support-request";
const idempotencyKey = "denial-code-test-key-123456";

const target = {
	storeId,
	sellerAccountId: "seller-456",
	storeName: "測試商店",
};

const preflight = {
	allowed: true,
	target,
	actor: { adminId: "admin-789", displayName: "ADM 測試員" },
	reasonOptions: [
		{ code: reasonCode, label: "客服案件處理", caseReferenceRequired: false },
	],
	capabilities: ["storefront.read", "products.read", "orders.read"],
	ttlSeconds: 600,
	idleSeconds: 900,
	caseReferenceRequired: false,
};

function jsonResponse(data: unknown, status = 200): Response {
	return Response.json(data, { status });
}

function request(): NextRequest {
	return new NextRequest("http://localhost/api/admin/delegated-operations", {
		method: "POST",
		headers: {
			"Content-Type": "application/x-www-form-urlencoded",
			Origin: admOrigin,
			Host: admHost,
		},
		body: new URLSearchParams({
			storeId,
			reasonCode,
			ttlSeconds: "600",
			idempotencyKey,
		}).toString(),
	});
}

async function startFailureCodeFor(create: Response): Promise<string | null> {
	const POST = await loadRoute();
	let calls = 0;
	globalThis.fetch = async () => {
		calls += 1;
		if (calls === 1) return jsonResponse({ code: 0, data: preflight });
		if (calls === 2) return create;
		throw new Error(`unexpected upstream call ${calls}`);
	};
	try {
		const response = await POST(request());
		assert.equal(response.status, 303);
		const location = new URL(response.headers.get("location") ?? "", admOrigin);
		assert.equal(location.pathname, `/admin/merchants/${storeId}`);
		return location.searchParams.get("delegation_error");
	} finally {
		globalThis.fetch = realFetch;
	}
}

test("建立端點的 404 以業務碼分派，不以 HTTP status 分派", async () => {
	const neverGranted = await startFailureCodeFor(
		jsonResponse(
			{ code: 9286, message: "找不到此店家的代行營運授權設定" },
			404,
		),
	);
	const gone = await startFailureCodeFor(
		jsonResponse(
			{ code: 9264, message: "此店家的代行營運授權已撤回或已到期" },
			404,
		),
	);
	const routeMissing = await startFailureCodeFor(
		new Response("<!doctype html>not found", {
			status: 404,
			headers: { "Content-Type": "text/html" },
		}),
	);

	assert.equal(neverGranted, "9286");
	assert.equal(gone, "9264");
	assert.equal(routeMissing, "DELEGATED_OPERATION_UNAVAILABLE");

	assert.equal(
		new Set([neverGranted, gone, routeMissing]).size,
		3,
		"三種 404 必須帶回三個不同的原因碼",
	);
});

const requireFromTest = createRequire(__filename);
requireFromTest.extensions[".css"] = () => {};

interface ReactLike {
	createElement: (
		type: unknown,
		props?: unknown,
		...children: unknown[]
	) => unknown;
}

const { createElement } = requireFromTest("react") as ReactLike;
const { renderToStaticMarkup } = requireFromTest("react-dom/server") as {
	renderToStaticMarkup: (element: unknown) => string;
};
const { QueryClient, QueryClientProvider } = requireFromTest(
	"@tanstack/react-query",
) as {
	QueryClient: new (options?: unknown) => unknown;
	QueryClientProvider: unknown;
};
const { SearchParamsContext } = requireFromTest(
	"next/dist/shared/lib/hooks-client-context.shared-runtime",
) as { SearchParamsContext: { Provider: unknown } };
const MerchantOperationEntry = requireFromTest(
	"../src/features/delegated-operations/components/MerchantOperationEntry",
).default as unknown;

function renderStartError(code: string): string {
	const search = new URLSearchParams({
		delegation_store: storeId,
		delegation_error: code,
		delegation_key: idempotencyKey,
	});
	return renderToStaticMarkup(
		createElement(
			SearchParamsContext.Provider,
			{ value: search },
			createElement(
				QueryClientProvider,
				{
					client: new QueryClient({
						defaultOptions: { queries: { retry: false } },
					}),
				},
				createElement(MerchantOperationEntry, { storeId, enabled: true }),
			),
		),
	);
}

test("代行入口把 9286 與 9264 譯成兩句不同的話", () => {
	const neverGranted = renderStartError("9286");
	const gone = renderStartError("9264");

	assert.match(neverGranted, /尚未開通/u);
	assert.doesNotMatch(
		neverGranted,
		/此環境尚未啟用代行營運服務/u,
		"「這家店沒開通」不得被講成「整個環境沒有代行服務」",
	);
	assert.match(gone, /已撤回或已到期/u);
	assert.match(gone, /重新開通/u);

	assert.notEqual(
		neverGranted,
		gone,
		"9286 與 9264 的畫面文字相同＝一碼兩義又回來了",
	);
});
