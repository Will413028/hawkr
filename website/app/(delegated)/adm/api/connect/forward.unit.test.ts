import { expect, test, vi } from "vitest";

const IDENTITY = "header.identity.signature";
const ORIGIN = "http://localhost:3000";
const SESSION_ID = "0196a2b0-0000-7000-8000-000000000001";
const SERVICE = "hawkr.catalog.v1alpha1.SellerCatalogAppService";
const DELEGATION = "hawkr.admin.delegation.v1alpha1.DelegationAdminService";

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
) {
	const calls: FetchCall[] = [];
	const original = globalThis.fetch;
	globalThis.fetch = (async (input: unknown, init: RequestInit = {}) => {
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
		identity?: boolean;
		xhr?: boolean;
		contentType?: string;
		headers?: Record<string, string>;
		sessionId?: string | null;
		method?: string;
		host?: string;
		origin?: string;
	} = {},
): Request {
	const headers = new Headers(over.headers ?? {});
	if (over.identity !== false) {
		headers.set("cf-access-jwt-assertion", IDENTITY);
	}
	if (over.xhr !== false) headers.set("x-requested-with", "XMLHttpRequest");
	headers.set("origin", over.origin ?? ORIGIN);
	headers.set("content-type", over.contentType ?? "application/json");
	if (over.sessionId !== null) {
		headers.set("x-page-session-id", over.sessionId ?? SESSION_ID);
	}
	if (over.host) headers.set("host", over.host);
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

test("Connect 轉送：帶管理員身分與工作階段 ID 打到同一個 procedure", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(request(), ctx());
		expect(res.status).toBe(200);
		expect(stub.calls.length).toBe(1);
		const [call] = stub.calls;
		expect(call.url.endsWith(`/${SERVICE}/ListMyProducts`)).toBe(true);
		expect(call.url.includes(IDENTITY)).toBe(false);
		const sent = new Headers(call.init.headers);
		expect(sent.get("Authorization")).toBe(`Bearer ${IDENTITY}`);
		expect(sent.get("X-Delegation-Session")).toBe(SESSION_ID);
		expect(sent.get("Content-Type")).toBe("application/json");
		expect(await res.text()).toBe('{"products":[]}');
		expect(res.headers.get("cache-control")).toBe("private, no-store");
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：瀏覽器自帶的 Authorization 與 cookie 被丟掉", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		await handler(
			request({
				headers: {
					authorization: "Bearer browser-supplied",
					cookie: "session=browser-supplied",
				},
			}),
			ctx(),
		);
		const sent = new Headers(stub.calls[0].init.headers);
		expect(sent.get("Authorization")).toBe(`Bearer ${IDENTITY}`);
		expect(sent.get("Cookie")).toBeNull();
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：沒有管理員身分回 401 且不打上游", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(request({ identity: false }), ctx());
		expect(res.status).toBe(401);
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("ADMIN_DEV_TOKEN 只在非正式環境使用", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		vi.stubEnv("ADMIN_DEV_TOKEN", "local-dev-admin-token");
		const local = await handler(request({ identity: false }), ctx());
		expect(local.status).toBe(200);
		expect(new Headers(stub.calls[0].init.headers).get("Authorization")).toBe(
			"Bearer local-dev-admin-token",
		);

		vi.stubEnv("NODE_ENV", "production");
		vi.stubEnv("WORKSPACE_ORIGIN", ORIGIN);
		const production = await handler(request({ identity: false }), ctx());
		expect(production.status).toBe(401);
		expect(stub.calls.length).toBe(1);
	} finally {
		vi.unstubAllEnvs();
		stub.restore();
	}
});

test("只有工作區網域轉送；正式環境沒設定網域時一律拒絕", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		vi.stubEnv("WORKSPACE_ORIGIN", "https://workspace.example");
		for (const host of ["www.example", "preview-abc.vercel.app"]) {
			const res = await handler(request({ host }), ctx());
			expect(res.status).toBe(404);
		}
		vi.stubEnv("WORKSPACE_ORIGIN", "");
		vi.stubEnv("NODE_ENV", "production");
		const unset = await handler(request({ host: "workspace.example" }), ctx());
		expect(unset.status).toBe(404);
		expect(stub.calls.length).toBe(0);
	} finally {
		vi.unstubAllEnvs();
		stub.restore();
	}
});

test("DelegationAdminService 只放行 GetSession、EndSession、GetSessionSummary", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		for (const method of [
			"RevokeSession",
			"CreateSession",
			"ListSessions",
			"ListAuditLogs",
			"ListSessionAuditLogs",
			"CreateDelegationHandoff",
		]) {
			const res = await handler(request(), ctx(DELEGATION, method));
			expect(res.status, method).toBe(404);
		}
		expect(stub.calls.length).toBe(0);
		for (const method of ["GetSession", "EndSession", "GetSessionSummary"]) {
			const res = await handler(request(), ctx(DELEGATION, method));
			expect(res.status, method).toBe(200);
		}
		expect(stub.calls.length).toBe(3);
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

test.each(["https://evil.example", "http://localhost:3000.evil.example"])(
	"Connect 轉送：Origin %s 回 403 且不打上游",
	async (origin) => {
		const handler = await post();
		const stub = stubFetch();
		try {
			const res = await handler(request({ origin }), ctx());
			expect(res.status).toBe(403);
			expect(stub.calls.length).toBe(0);
		} finally {
			stub.restore();
		}
	},
);

test("Connect 轉送：只放行白名單 service 與它的方法", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		for (const [service, method] of [
			["hawkr.social.v1alpha1.SocialAppService", "ListStoreComments"],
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

test.each([
	[
		"hawkr.social.v1alpha1.SocialAppService",
		[
			"CancelPostSchedule",
			"CreatePost",
			"DeletePost",
			"GetMyPost",
			"GetStoreSocialSummary",
			"ListMyPosts",
			"PublishPost",
			"SchedulePost",
			"UnpublishPost",
			"UpdatePost",
		],
		["ListStoreComments", "CreateComment", "ListMySanctions"],
	],
	[
		"hawkr.media.v1alpha1.MediaAppService",
		["BeginUpload", "CompleteUpload", "GetUpload"],
		["BeginSecureUpload", "NoSuchMethod"],
	],
	[
		"hawkr.ordering.v1alpha1.OrderingAppService",
		[
			"GetSellerOrder",
			"GetSellerOrderStatusCounts",
			"ListSellerOrders",
			"RevealRecipientContact",
			"ShipOrder",
			"CancelSellerOrder",
			"RefundSellerOrder",
		],
		[
			"ConfirmCheckout",
			"ConfirmReceipt",
			"GetOrder",
			"ListOrders",
			"ListAfterSales",
			"GetAfterSale",
			"ListSellerAfterSales",
			"GetSellerAfterSale",
			"ApproveReturnRequest",
			"RejectReturnRequest",
			"RefundReturnWithoutShipping",
			"ConfirmReturnReceipt",
			"ExtendReturnConfirmation",
			"ApproveNotReceivedReport",
			"RejectNotReceivedReport",
		],
	],
])(
	"Connect 轉送：%s 只放行代行可用的方法",
	async (service, allowed, denied) => {
		const handler = await post();
		const stub = stubFetch();
		try {
			for (const method of denied) {
				const res = await handler(request(), ctx(service, method));
				expect(res.status).toBe(404);
			}
			expect(stub.calls.length).toBe(0);
			for (const method of allowed) {
				const res = await handler(request(), ctx(service, method));
				expect(res.status).toBe(200);
			}
			expect(stub.calls.length).toBe(allowed.length);
		} finally {
			stub.restore();
		}
	},
);

test("Connect 轉送：SellerAppService 只放行 GetMyStore 與 UpdateMyStore", async () => {
	const handler = await post();
	const stub = stubFetch();
	const service = "hawkr.seller.v1alpha1.SellerAppService";
	try {
		for (const method of ["SubmitKYC", "CloseMyStore"]) {
			const res = await handler(request(), ctx(service, method));
			expect(res.status).toBe(404);
		}
		expect(stub.calls.length).toBe(0);
		const ok = await handler(request(), ctx(service, "GetMyStore"));
		expect(ok.status).toBe(200);
		expect(stub.calls.length).toBe(1);
		expect(stub.calls[0].url.endsWith(`/${service}/GetMyStore`)).toBe(true);
		const saved = await handler(request(), ctx(service, "UpdateMyStore"));
		expect(saved.status).toBe(200);
		expect(stub.calls[1]?.url.endsWith(`/${service}/UpdateMyStore`)).toBe(true);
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

test.each([
	"X-Delegation-Session",
	"X-HK-Operation-Session",
	"X-HK-Origin-Auth",
])("Connect 轉送：瀏覽器自帶的保留標頭 %s 被拒", async (header) => {
	const handler = await post();
	const stub = stubFetch();
	try {
		const res = await handler(
			request({ headers: { [header]: "spoofed" } }),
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

test("Connect 轉送：缺少或字元不合的工作階段 ID 回 400 且不打上游", async () => {
	const handler = await post();
	const stub = stubFetch();
	try {
		for (const sessionId of [null, "a/b", "a".repeat(65)]) {
			const res = await handler(request({ sessionId }), ctx());
			expect(res.status).toBe(400);
		}
		expect(stub.calls.length).toBe(0);
	} finally {
		stub.restore();
	}
});

test("Connect 轉送：上游的轉址不跟隨，回 502", async () => {
	const handler = await post();
	const stub = stubFetch(
		() => new Response(null, { status: 302, headers: { location: "/login" } }),
	);
	try {
		const res = await handler(request(), ctx());
		expect(res.status).toBe(502);
		expect(stub.calls[0].init.redirect).toBe("manual");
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
