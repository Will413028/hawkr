import assert from "node:assert/strict";
import test from "node:test";
import { fromJson } from "@bufbuild/protobuf";
import { UpdatePostRequestSchema } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";

const IDENTITY = "header.identity.signature";
const SESSION_ID = "0196a2b0-0000-7000-8000-000000000001";
const LOCAL_ORIGIN = "http://localhost:3000";

interface RouteCase {
	module: string;
	method: "GET" | "POST" | "PATCH" | "DELETE";

	handler: "GET" | "POST" | "PATCH";
	params: Record<string, string>;

	bff: string;
}

const REFUSED_WRITES: RouteCase[] = [
	{
		module: "storefront/[storeId]",
		method: "PATCH",
		handler: "PATCH",
		params: { storeId: "4" },
		bff: "/adm/api/storefront/4",
	},
	{
		module: "storefront/[storeId]/logo",
		method: "POST",
		handler: "POST",
		params: { storeId: "4" },
		bff: "/adm/api/storefront/4/logo",
	},
	{
		module: "storefront/[storeId]/cover",
		method: "POST",
		handler: "POST",
		params: { storeId: "4" },
		bff: "/adm/api/storefront/4/cover",
	},
];

type Handler = (
	request: Request,
	context: { params: Promise<Record<string, string>> },
) => Promise<Response>;

async function loadHandler(route: RouteCase): Promise<Handler> {
	const mod = (await import(
		`../app/(delegated)/adm/api/${route.module}/route`
	)) as Record<string, Handler>;
	const handler = mod[route.handler];
	assert.equal(
		typeof handler,
		"function",
		`${route.module} 沒有 export ${route.handler}`,
	);
	return handler;
}

interface FetchCall {
	url: string;
	init: RequestInit;
}

function stubFetch(
	responder: (call: FetchCall) => Response | Promise<Response> = () =>
		Response.json({ code: 0, message: "success", data: { ok: true } }),
): { calls: FetchCall[]; restore(): void } {
	const calls: FetchCall[] = [];
	const original = globalThis.fetch;
	globalThis.fetch = (async (input: unknown, init: RequestInit = {}) => {
		const call = { url: String(input), init };
		calls.push(call);
		return responder(call);
	}) as typeof fetch;
	return {
		calls,
		restore() {
			globalThis.fetch = original;
		},
	};
}

function buildRequest(
	route: RouteCase,
	overrides: {
		identity?: boolean;
		xhr?: boolean;
		origin?: string | null;
		headers?: Record<string, string>;
		body?: string;
	} = {},
): Request {
	const headers = new Headers(overrides.headers ?? {});
	if (overrides.identity !== false) {
		headers.set("cf-access-jwt-assertion", IDENTITY);
	}
	headers.set("x-page-session-id", SESSION_ID);
	if (route.method !== "GET") {
		if (overrides.xhr !== false)
			headers.set("x-requested-with", "XMLHttpRequest");
		const origin =
			overrides.origin === undefined ? LOCAL_ORIGIN : overrides.origin;
		if (origin !== null) headers.set("origin", origin);
	}
	return new Request(`${LOCAL_ORIGIN}${route.bff}`, {
		method: route.method,
		headers,
		body: route.method === "GET" ? undefined : (overrides.body ?? "{}"),
	});
}

function contextOf(route: RouteCase) {
	return { params: Promise.resolve(route.params) };
}

async function codeOf(response: Response): Promise<unknown> {
	return ((await response.json()) as { code: unknown }).code;
}

test("沒有管理員身分：401 且一次都不打上游", async () => {
	for (const route of REFUSED_WRITES) {
		const handler = await loadHandler(route);
		const fetchStub = stubFetch(() => {
			throw new Error(`${route.bff} 在沒有身分時打了上游`);
		});
		try {
			const response = await handler(
				buildRequest(route, { identity: false }),
				contextOf(route),
			);
			assert.equal(response.status, 401, route.bff);
			assert.equal(await codeOf(response), "IDENTITY_MISSING", route.bff);
			assert.equal(fetchStub.calls.length, 0, route.bff);
		} finally {
			fetchStub.restore();
		}
	}
});

test("非 GET 缺 X-Requested-With 或 Origin 不符：403，且不打上游", async () => {
	assert.equal(
		REFUSED_WRITES.length,
		3,
		"mutation 路由數不對，這張表可能被改壞了",
	);
	for (const route of REFUSED_WRITES) {
		const handler = await loadHandler(route);
		for (const overrides of [
			{ xhr: false },
			{ origin: null },
			{ origin: "https://evil.example" },
			{ origin: `${LOCAL_ORIGIN}.evil.example` },
		]) {
			const fetchStub = stubFetch(() => {
				throw new Error(`${route.bff} 在 CSRF 檢查失敗時打了上游`);
			});
			try {
				const response = await handler(
					buildRequest(route, overrides),
					contextOf(route),
				);
				assert.equal(
					response.status,
					403,
					`${route.bff} ${JSON.stringify(overrides)}`,
				);
				assert.equal(await codeOf(response), "CSRF_REJECTED", route.bff);
				assert.equal(fetchStub.calls.length, 0, route.bff);
			} finally {
				fetchStub.restore();
			}
		}
	}
});

test("瀏覽器帶保留 header 即拒絕", async () => {
	for (const header of [
		"x-delegation-session",
		"x-hk-operation-session",
		"x-hk-origin-auth",
	]) {
		const route = REFUSED_WRITES[0];
		const handler = await loadHandler(route);
		const fetchStub = stubFetch(() => {
			throw new Error("保留 header 被放行到上游");
		});
		try {
			const response = await handler(
				buildRequest(route, { headers: { [header]: "spoofed" } }),
				contextOf(route),
			);
			assert.equal(response.status, 400, header);
			assert.equal(await codeOf(response), "RESERVED_HEADER", header);
			assert.equal(fetchStub.calls.length, 0, header);
		} finally {
			fetchStub.restore();
		}
	}
});

test("店面寫入暫不可用：503／503，一次都不打上游", async () => {
	for (const route of REFUSED_WRITES) {
		const handler = await loadHandler(route);
		const fetchStub = stubFetch(() => {
			throw new Error(`${route.bff} 打了上游`);
		});
		try {
			const response = await handler(buildRequest(route), contextOf(route));
			assert.equal(response.status, 503, route.bff);
			assert.equal(await codeOf(response), 503, route.bff);
			assert.equal(fetchStub.calls.length, 0, route.bff);

			const malformed = await handler(
				buildRequest(route, { headers: { "Idempotency-Key": "short" } }),
				contextOf(route),
			);
			assert.equal(malformed.status, 400, route.bff);
			assert.equal(await codeOf(malformed), "INVALID_IDEMPOTENCY_KEY");
		} finally {
			fetchStub.restore();
		}
	}
});

const SERVICE = "hawkr.social.v1alpha1.SocialAppService";
const POST_ID = "5f0c9a52-7a4e-4f0b-8d2e-3b7c2a1d9e11";

const KEY_HEX = "0a1b2c3d4e5f4a6b8c7d9e0f1a2b3c4d";
const REQUEST_ID = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d";

interface ConnectCase {
	name: string;
	module: string;
	method: "GET" | "POST" | "PATCH";
	handler: "GET" | "POST" | "PATCH";
	params: Record<string, string>;
	bff: string;
	procedure: string;
	body?: Record<string, unknown>;
	reply: Record<string, unknown>;
}

const POST_REPLY = {
	post: { id: POST_ID, etag: "7", body: "內文", status: "POST_STATUS_DRAFT" },
};

const CONNECT_POST_ROUTES: ConnectCase[] = [
	{
		name: "list",
		module: "posts/[storeId]",
		method: "GET",
		handler: "GET",
		params: { storeId: "4" },
		bff: "/adm/api/posts/4?page_size=20",
		procedure: "ListMyPosts",
		reply: { posts: [], nextPageToken: "" },
	},
	{
		name: "summary",
		module: "posts/[storeId]/summary",
		method: "GET",
		handler: "GET",
		params: { storeId: "4" },
		bff: "/adm/api/posts/4/summary",
		procedure: "GetStoreSocialSummary",
		reply: { postCounts: [], scheduledPostCount: "0" },
	},
	{
		name: "create",
		module: "posts/[storeId]",
		method: "POST",
		handler: "POST",
		params: { storeId: "4" },
		bff: "/adm/api/posts/4",
		procedure: "CreatePost",
		body: { content: "內文" },
		reply: POST_REPLY,
	},
	{
		name: "get",
		module: "posts/[storeId]/[postId]",
		method: "GET",
		handler: "GET",
		params: { storeId: "4", postId: POST_ID },
		bff: `/adm/api/posts/4/${POST_ID}`,
		procedure: "GetMyPost",
		reply: POST_REPLY,
	},
	{
		name: "update",
		module: "posts/[storeId]/[postId]",
		method: "PATCH",
		handler: "PATCH",
		params: { storeId: "4", postId: POST_ID },
		bff: `/adm/api/posts/4/${POST_ID}`,
		procedure: "UpdatePost",
		body: { expectedVersion: "7", content: "新" },
		reply: POST_REPLY,
	},
	{
		name: "publish",
		module: "posts/[storeId]/[postId]/publish",
		method: "POST",
		handler: "POST",
		params: { storeId: "4", postId: POST_ID },
		bff: `/adm/api/posts/4/${POST_ID}/publish`,
		procedure: "PublishPost",
		body: { expectedVersion: "7" },
		reply: POST_REPLY,
	},
	{
		name: "schedule",
		module: "posts/[storeId]/[postId]/publish",
		method: "POST",
		handler: "POST",
		params: { storeId: "4", postId: POST_ID },
		bff: `/adm/api/posts/4/${POST_ID}/publish`,
		procedure: "SchedulePost",
		body: {
			expectedVersion: "7",
			publishMode: "scheduled",
			scheduledPublishAt: "2030-01-01T00:00:00Z",
		},
		reply: POST_REPLY,
	},
	{
		name: "unpublish",
		module: "posts/[storeId]/[postId]/unpublish",
		method: "POST",
		handler: "POST",
		params: { storeId: "4", postId: POST_ID },
		bff: `/adm/api/posts/4/${POST_ID}/unpublish`,
		procedure: "UnpublishPost",
		body: { expectedVersion: "7" },
		reply: POST_REPLY,
	},
];

function connectRequest(
	route: ConnectCase,
	extra: { identity?: boolean; key?: string | null; body?: unknown } = {},
): Request {
	const headers = new Headers();
	if (extra.identity !== false) {
		headers.set("cf-access-jwt-assertion", IDENTITY);
	}
	headers.set("x-page-session-id", SESSION_ID);
	if (route.method !== "GET") {
		headers.set("x-requested-with", "XMLHttpRequest");
		headers.set("origin", LOCAL_ORIGIN);
		if (extra.key !== null) {
			headers.set("idempotency-key", extra.key ?? `adm-${KEY_HEX}`);
		}
	}
	return new Request(`${LOCAL_ORIGIN}${route.bff}`, {
		method: route.method,
		headers,
		body:
			route.method === "GET"
				? undefined
				: JSON.stringify(extra.body ?? route.body ?? {}),
	});
}

async function loadConnectHandler(route: ConnectCase): Promise<Handler> {
	const mod = (await import(
		`../app/(delegated)/adm/api/${route.module}/route`
	)) as Record<string, Handler>;
	return mod[route.handler] as Handler;
}

function connectContext(route: ConnectCase) {
	return { params: Promise.resolve(route.params) };
}

function connectReply(call: FetchCall, route: ConnectCase): Response {
	assert.ok(
		call.url.includes(`/${SERVICE}/${route.procedure}`),
		`${route.name} → ${call.url}`,
	);
	return Response.json(route.reply);
}

test("代行貼文的 BFF 打 SocialAppService 的 Connect 方法，帶管理員身分與工作階段 ID", async () => {
	assert.equal(CONNECT_POST_ROUTES.length, 8);
	for (const route of CONNECT_POST_ROUTES) {
		const handler = await loadConnectHandler(route);
		const stub = stubFetch((call) => connectReply(call, route));
		try {
			const response = await handler(
				connectRequest(route),
				connectContext(route),
			);
			assert.equal(response.status, 200, route.name);
			assert.equal(response.headers.get("cache-control"), "private, no-store");
			assert.equal(stub.calls.length, 1, route.name);
			const call = stub.calls[0];
			assert.ok(!call.url.includes("/admin/sellers/"), route.name);
			assert.equal(call.init.redirect, "error", route.name);
			const sent = new Headers(call.init.headers);
			assert.equal(sent.get("Authorization"), `Bearer ${IDENTITY}`, route.name);
			assert.equal(sent.get("X-Delegation-Session"), SESSION_ID, route.name);
			assert.ok(!call.url.includes(IDENTITY), route.name);
			assert.ok(!String(call.init.body ?? "").includes(IDENTITY), route.name);
			const payload = (await response.json()) as { code: number };
			assert.equal(payload.code, 0, route.name);
		} finally {
			stub.restore();
		}
	}
});

test("代行貼文寫入：Idempotency-Key 轉成 request_id，etag 進 Connect 請求", async () => {
	const route = CONNECT_POST_ROUTES.find(
		(r) => r.name === "update",
	) as ConnectCase;
	const stub = stubFetch((call) => connectReply(call, route));
	try {
		await (await loadConnectHandler(route))(
			connectRequest(route),
			connectContext(route),
		);
		const raw = stub.calls[0].init.body;
		const text =
			raw instanceof Uint8Array ? new TextDecoder().decode(raw) : String(raw);
		const sent = fromJson(UpdatePostRequestSchema, JSON.parse(text) as never);
		assert.equal(sent.requestId, REQUEST_ID);
		assert.equal("operation" in sent, false);
		assert.equal(sent.post?.id, POST_ID);
		assert.equal(sent.post?.etag, "7");
		assert.equal(sent.post?.body, "新");
		assert.deepEqual(sent.updateMask?.paths, ["body"]);
	} finally {
		stub.restore();
	}
});

test("代行貼文的送出前檢查：沒身分 401、CSRF 403、缺 Idempotency-Key 400", async () => {
	for (const route of CONNECT_POST_ROUTES) {
		const handler = await loadConnectHandler(route);
		const fail = () =>
			stubFetch(() => {
				throw new Error(`${route.name} 在檢查失敗時打了上游`);
			});
		let stub = fail();
		try {
			const response = await handler(
				connectRequest(route, { identity: false }),
				connectContext(route),
			);
			assert.equal(response.status, 401, route.name);
			assert.equal(await codeOf(response), "IDENTITY_MISSING", route.name);
			assert.equal(stub.calls.length, 0, route.name);
		} finally {
			stub.restore();
		}
		if (route.method === "GET") continue;
		stub = fail();
		try {
			const noKey = await handler(
				connectRequest(route, { key: null }),
				connectContext(route),
			);
			assert.equal(noKey.status, 400, `${route.name} 缺 Idempotency-Key`);
			const headers = new Headers({
				"cf-access-jwt-assertion": IDENTITY,
				"x-page-session-id": SESSION_ID,
				"idempotency-key": `adm-${KEY_HEX}`,
			});
			const csrf = await handler(
				new Request(`${LOCAL_ORIGIN}${route.bff}`, {
					method: route.method,
					headers,
					body: JSON.stringify(route.body),
				}),
				connectContext(route),
			);
			assert.equal(csrf.status, 403, route.name);
			assert.equal(stub.calls.length, 0, route.name);
		} finally {
			stub.restore();
		}
	}
});

test("代行貼文：Connect 的失敗對回瀏覽器認得的業務碼，不透傳訊息", async () => {
	const route = CONNECT_POST_ROUTES.find(
		(r) => r.name === "publish",
	) as ConnectCase;
	const cases: Array<[string, number, number]> = [
		["permission_denied", 403, 9262],
		["aborted", 409, 9266],
		["not_found", 404, 9275],
		["invalid_argument", 400, 9260],
	];
	for (const [connectCode, status, code] of cases) {
		const stub = stubFetch(() =>
			Response.json(
				{ code: connectCode, message: "內部細節 secret-detail" },
				{ status },
			),
		);
		try {
			const response = await (await loadConnectHandler(route))(
				connectRequest(route),
				connectContext(route),
			);
			assert.equal(response.status, status, connectCode);
			const text = await response.text();
			assert.equal((JSON.parse(text) as { code: number }).code, code);
			assert.ok(!text.includes("secret-detail"), "訊息不得透傳");
		} finally {
			stub.restore();
		}
	}
});

test("代行貼文：登入失效回 401，不假裝工作階段被撤銷", async () => {
	const route = CONNECT_POST_ROUTES.find(
		(r) => r.name === "publish",
	) as ConnectCase;
	const stub = stubFetch(() =>
		Response.json({ code: "unauthenticated" }, { status: 401 }),
	);
	try {
		const response = await (await loadConnectHandler(route))(
			connectRequest(route),
			connectContext(route),
		);
		assert.equal(response.status, 401);
		assert.equal(await codeOf(response), 401);
	} finally {
		stub.restore();
	}
});
