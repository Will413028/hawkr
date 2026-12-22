import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "./client";
import { delegatedFetch } from "./delegated";

function jsonResponse(body: unknown, init: { status?: number } = {}): Response {
	return new Response(JSON.stringify(body), {
		status: init.status ?? 200,
		headers: { "content-type": "application/json" },
	});
}

function stubBrowser(response: Response | (() => Response)) {
	const fetchSpy = vi.fn(async () =>
		typeof response === "function" ? response() : response,
	);
	vi.stubGlobal("window", {
		location: {
			pathname: "/adm/0196a2b0-0000-7000-8000-000000000001/products",
		},
	});
	vi.stubGlobal("fetch", fetchSpy);
	return fetchSpy;
}

function lastCall(fetchSpy: ReturnType<typeof vi.fn>) {
	const [url, init] = fetchSpy.mock.calls.at(-1) as [string, RequestInit];
	return { url, init, headers: new Headers(init.headers) };
}

afterEach(() => {
	vi.unstubAllGlobals();
});

describe("delegatedFetch", () => {
	it("打同源 /adm/api 且不補 /app（不得重用 client.ts 的 buildUrl）", async () => {
		const fetchSpy = stubBrowser(
			jsonResponse({ code: 0, data: { total: "3" } }),
		);
		const env = await delegatedFetch<{ total: string }>("/posts", {
			query: { page: 1, page_size: 20, keyword: undefined },
		});

		const { url, init } = lastCall(fetchSpy);
		expect(url).toBe("/adm/api/posts?page=1&page_size=20");
		expect(url).not.toContain("/app/");
		expect(init.credentials).toBe("same-origin");
		expect(init.cache).toBe("no-store");
		expect(init.redirect).toBe("manual");
		expect(env.data.total).toBe("3");
	});

	it("非 GET 帶 BFF 的 CSRF header 與 Idempotency-Key", async () => {
		const fetchSpy = stubBrowser(jsonResponse({ code: 0, data: {} }));
		await delegatedFetch("/posts/9/publish", {
			method: "POST",
			json: { expectedVersion: "12" },
			idempotencyKey: "adm-9-publish-1",
		});

		const { url, init, headers } = lastCall(fetchSpy);
		expect(url).toBe("/adm/api/posts/9/publish");
		expect(headers.get("X-Requested-With")).toBe("XMLHttpRequest");
		expect(headers.get("Idempotency-Key")).toBe("adm-9-publish-1");
		expect(headers.get("Content-Type")).toBe("application/json");
		expect(JSON.parse(String(init.body))).toEqual({
			expectedVersion: "12",
		});
	});

	it("GET 不帶 X-Requested-With，也不帶 Idempotency-Key", async () => {
		const fetchSpy = stubBrowser(jsonResponse({ code: 0, data: null }));
		await delegatedFetch("/orders");
		const { headers } = lastCall(fetchSpy);
		expect(headers.get("X-Requested-With")).toBeNull();
		expect(headers.get("Idempotency-Key")).toBeNull();
	});

	it("業務碼非 0 一律 throw，且 code 讀得到（終態 9270/9271/9272 靠它判定）", async () => {
		stubBrowser(jsonResponse({ code: 9270, traceId: "t-1" }, { status: 401 }));
		const error = await delegatedFetch("/products").catch((e) => e);
		expect(error).toBeInstanceOf(ApiClientError);
		expect((error as ApiClientError).code).toBe(9270);
		expect((error as ApiClientError).status).toBe(401);
	});

	it("throwOnHttpError:false 時把 envelope 交回呼叫端（repo 的 404 分支靠它）", async () => {
		stubBrowser(jsonResponse({ code: 0, data: null }, { status: 404 }));
		const env = await delegatedFetch("/products/404", {
			throwOnHttpError: false,
		});
		expect(env.data).toBeNull();
	});

	it("帶分頁網址裡的工作階段 ID", async () => {
		const fetchSpy = stubBrowser(jsonResponse({ code: 0, data: null }));
		await delegatedFetch("/orders");
		expect(lastCall(fetchSpy).headers.get("X-Page-Session-Id")).toBe(
			"0196a2b0-0000-7000-8000-000000000001",
		);
	});

	it("轉址與不透明回應都是登入失效（401）", async () => {
		const opaque = () =>
			({ type: "opaqueredirect", status: 0 }) as unknown as Response;
		for (const reply of [() => new Response(null, { status: 307 }), opaque]) {
			stubBrowser(reply);
			const error = await delegatedFetch("/posts/1").catch((e) => e);
			expect(error).toBeInstanceOf(ApiClientError);
			expect((error as ApiClientError).status).toBe(401);
		}
	});

	it("伺服器側直接擋下：工作階段 ID 取自分頁網址，SSR 沒有它", async () => {
		const fetchSpy = vi.fn();
		vi.stubGlobal("fetch", fetchSpy);
		await expect(delegatedFetch("/products")).rejects.toThrow(/browser/);
		expect(fetchSpy).not.toHaveBeenCalled();
	});
});
