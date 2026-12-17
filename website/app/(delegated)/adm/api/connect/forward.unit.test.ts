import { expect, test } from "vitest";
import { getDelegatedCookieName } from "@/features/delegated-operations/server/session";

const CREDENTIAL = "dops_test_credential_0123456789abcdef";
const ORIGIN = "http://localhost:3000";
const STORE_ID = "4";
const SERVICE = "hawkr.catalog.v1alpha1.SellerCatalogAppService";

type Handler = (
	request: Request,
	context: { params: Promise<{ service: string; method: string }> },
) => Promise<Response>;

async function post(): Promise<Handler> {
	const mod = (await import("./[service]/[method]/route")) as { POST: Handler };
	return mod.POST;
}

interface FetchCall {
	url: string;
	init: RequestInit;
}

function stubFetch(
	responder: () => Response = () =>
		new Response('{"products":[]}', {
			status: 200,
			headers: { "content-type": "application/json" },
		}),
	currentStoreId = STORE_ID,
) {
	const calls: FetchCall[] = [];
	const original = globalThis.fetch;
	globalThis.fetch = (async (input: unknown, init: RequestInit = {}) => {
		if (String(input).endsWith("/admin/delegated-operations/current")) {
			return Response.json({
				code: 0,
				data: { target: { storeId: currentStoreId } },
			});
		}
		calls.push({ url: String(input), init });
		return responder();
	}) as typeof fetch;
	return {
		calls,
		restore() {
			globalThis.fetch = original;
		},
	};
}

function request(
	over: {
		cookie?: boolean;
		xhr?: boolean;
		contentType?: string;
		headers?: Record<string, string>;
		storeId?: string | null;
		method?: string;
	} = {},
): Request {
	const headers = new Headers(over.headers ?? {});
	if (over.cookie !== false) {
		headers.set("cookie", `${getDelegatedCookieName()}=${CREDENTIAL}`);
	}
	if (over.xhr !== false) headers.set("x-requested-with", "XMLHttpRequest");
	headers.set("origin", ORIGIN);
	headers.set("content-type", over.contentType ?? "application/json");
	if (over.storeId !== null) {
		headers.set("x-page-store-id", over.storeId ?? STORE_ID);
	}
	return new Request(
		`${ORIGIN}/adm/api/connect/${SERVICE}/${over.method ?? "ListMyProducts"}`,
		{
			method: "POST",
			headers,
			body: "{}",
		},
	);
}

const ctx = (service = SERVICE, method = "ListMyProducts") => ({
	params: Promise.resolve({ service, method }),
});

test("Connect 轉送：帶 session 標頭打到同一個 procedure，憑證不出現在 URL", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(request(), ctx());
		expect(res.status).toBe(200);
		expect(stub.calls.length).toBe(1);
		const [call] = stub.calls;
		expect(call.url.endsWith(`/${SERVICE}/ListMyProducts`)).toBe(true);
		expect(call.url.includes(CREDENTIAL)).toBe(false);
		const sent = new Headers(call.init.headers);
		expect(sent.get("X-HK-Operation-Session")).toBe(CREDENTIAL);
		expect(sent.get("Content-Type")).toBe("application/json");
		expect(await res.text()).toBe('{"products":[]}');
		expect(res.headers.get("cache-control")).toBe("private, no-store");
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：沒有憑證 cookie 回 401 且不打上游", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(request({ cookie: false }), ctx());
		expect(res.status).toBe(401);
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：缺 CSRF 標記回 403 且不打上游", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(request({ xhr: false }), ctx());
		expect(res.status).toBe(403);
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：只放行白名單 service 與它的方法", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		for (const [service, method] of [
			["hawkr.social.v1alpha1.SocialAppService", "ListMyPosts"],
			[SERVICE, "NoSuchMethod"],
			["hawkr.admin.seller.v1alpha1.AdminSellerGovernanceService", "X"],
		]) {
			const res = await handler(request(), ctx(service, method));
			expect(res.status).toBe(404);
		}
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：SellerAppService 只放行 GetMyStore", async () => {
	const handler = await post();
	const stub = stubFetch();
	const service = "hawkr.seller.v1alpha1.SellerAppService";
	try {
		for (const method of ["UpdateMyStore", "SubmitKYC", "CloseMyStore"]) {
			const res = await handler(request(), ctx(service, method));
			expect(res.status).toBe(404);
		}
		expect(stub.calls.length).toBe(0);
		const ok = await handler(request(), ctx(service, "GetMyStore"));
		expect(ok.status).toBe(200);
		expect(stub.calls.length).toBe(1);
		expect(stub.calls[0].url.endsWith(`/${service}/GetMyStore`)).toBe(true);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：拒絕非 JSON／proto 的內容型別", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(request({ contentType: "text/plain" }), ctx());
		expect(res.status).toBe(415);
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：瀏覽器自帶的保留標頭被拒", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(
			request({ headers: { "X-HK-Operation-Session": "forged" } }),
			ctx(),
		);
		expect(res.status).toBeGreaterThanOrEqual(400);
		expect(res.status).toBeLessThan(500);
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：上游的 Connect 錯誤狀態與本文原樣回給瀏覽器", async () => {
	const handler = await post();
	const stub = stubFetch(
		() =>
			new Response('{"code":"failed_precondition","message":"stale"}', {
				status: 400,
				headers: { "content-type": "application/json" },
			}),
	);
	try {
		const res = await handler(request(), ctx());
		expect(res.status).toBe(400);
		expect(await res.text()).toMatch(/failed_precondition/);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：session 目標店與頁面店不同回 403 且不打 procedure", async () => {
	const handler = await post();
	const stub = stubFetch(undefined, "9");
	try {
		const res = await handler(request(), ctx());
		expect(res.status).toBe(403);
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：缺或非數字的頁面店標頭回 400 且不打上游", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		for (const storeId of [null, "abc"]) {
			const res = await handler(request({ storeId }), ctx());
			expect(res.status).toBe(400);
		}
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：批次方法的 Connect-Timeout-Ms 夾在 proxy 上限內並轉發", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		await handler(
			request({
				method: "BatchArchiveProducts",
				headers: { "connect-timeout-ms": "999999" },
			}),
			ctx(SERVICE, "BatchArchiveProducts"),
		);
		await handler(
			request({ headers: { "connect-timeout-ms": "5000" } }),
			ctx(),
		);
		const sent = stub.calls.map((c) =>
			new Headers(c.init.headers).get("connect-timeout-ms"),
		);
		expect(sent).toEqual(["60000", "5000"]);
	} finally {
		stub.restore();
	}
});
