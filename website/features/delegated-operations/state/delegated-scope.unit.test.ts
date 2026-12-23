import { afterEach, describe, expect, it, vi } from "vitest";
import { createProductRepo } from "@/lib/products/repo";
import { createDelegatedRepos } from "@/lib/seller-data/delegated-repos";
import {
	OWNER_ONLY_CAPABILITIES,
	type SellerDataRepos,
} from "@/lib/seller-data/scope";
import { createDelegatedScope } from "./delegated-scope";

afterEach(() => {
	vi.unstubAllGlobals();
});

function scope() {
	return createDelegatedScope({
		storeId: "4",
		sessionId: "0196a2b0-0000-7000-8000-000000000001",
		repos: {} as SellerDataRepos,
		identity: { adminId: "a", storeId: "4", issuedAt: "", revision: 1 },
		summary: null,
		capabilities: ["products.read"],
	});
}

describe("delegated scope transport", () => {
	it("sends product RPCs to the delegated Connect forwarder with the CSRF marker and no seller cookie route", async () => {
		const calls: { url: string; headers: Headers; credentials?: string }[] = [];
		vi.stubGlobal("window", {
			location: {
				pathname: "/adm/0196a2b0-0000-7000-8000-000000000002/products",
			},
		});
		vi.stubGlobal(
			"fetch",
			vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
				calls.push({
					url: String(input instanceof Request ? input.url : input),
					headers: new Headers(init?.headers),
					credentials: init?.credentials,
				});
				return new Response("{}", {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			}),
		);
		const repo = createProductRepo(scope().transport);
		await repo.list({ pageSize: 20 });
		expect(calls).toHaveLength(1);
		expect(calls[0]?.url).toBe(
			"/adm/api/connect/hawkr.catalog.v1alpha1.SellerCatalogAppService/ListMyProducts",
		);
		expect(calls[0]?.headers.get("x-requested-with")).toBe("XMLHttpRequest");
		expect(calls[0]?.credentials).toBe("same-origin");
		expect(calls[0]?.headers.get("x-page-session-id")).toBe(
			"0196a2b0-0000-7000-8000-000000000002",
		);
	});

	it("saves the store through UpdateMyStore on the delegated forwarder without any contact path", async () => {
		const calls: { url: string; body: string }[] = [];
		vi.stubGlobal("window", {
			location: {
				pathname: "/adm/0196a2b0-0000-7000-8000-000000000002/storefront",
			},
		});
		vi.stubGlobal(
			"fetch",
			vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
				calls.push({
					url: String(input instanceof Request ? input.url : input),
					body: new TextDecoder().decode(init?.body as Uint8Array),
				});
				return new Response('{"store":{"etag":"e2"}}', {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			}),
		);
		const written = await createDelegatedRepos().storefront.updateMyStore({
			etag: "e1",
			storeName: "新店名",
		});
		expect(written.etag).toBe("e2");
		expect(calls.map((call) => call.url)).toEqual([
			"/adm/api/connect/hawkr.seller.v1alpha1.SellerAppService/UpdateMyStore",
		]);
		expect(JSON.parse(calls[0]?.body ?? "{}").updateMask).toBe("storeName");
	});

	it("creates, lists and uploads posts through the same forwarder with the owner's methods", async () => {
		const calls: { url: string; marker: string | null }[] = [];
		vi.stubGlobal("window", {
			location: {
				pathname: "/adm/0196a2b0-0000-7000-8000-000000000002/posts",
			},
		});
		vi.stubGlobal(
			"fetch",
			vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
				const url = String(input instanceof Request ? input.url : input);
				calls.push({
					url,
					marker: new Headers(init?.headers).get("x-requested-with"),
				});
				return new Response(
					url.endsWith("CreatePost") ? '{"post":{"id":"p"}}' : "{}",
					{ status: 200, headers: { "content-type": "application/json" } },
				);
			}),
		);
		const repos = createDelegatedRepos();
		await repos.posts.createSellerPost(
			{ content: "x", release: { kind: "publish" } },
			"0196a2b0-0000-4000-8000-000000000009",
		);
		await repos.posts.fetchSellerPosts("4", { filter: "draft" });
		await repos.posts.deleteSellerPost("p", "e1");
		expect(calls.map((call) => call.url)).toEqual([
			"/adm/api/connect/hawkr.social.v1alpha1.SocialAppService/CreatePost",
			expect.stringMatching(
				/^\/adm\/api\/connect\/hawkr\.social\.v1alpha1\.SocialAppService\/ListMyPosts/,
			),
			"/adm/api/connect/hawkr.social.v1alpha1.SocialAppService/DeletePost",
		]);
		expect(calls[0]?.marker).toBe("XMLHttpRequest");
	});

	it("names its own session for the public page refresh", () => {
		expect(scope().delegationSessionId).toBe(
			"0196a2b0-0000-7000-8000-000000000001",
		);
	});

	it("keeps the capability gate on the injected capabilities", () => {
		const s = scope();
		expect(s.hasCapability("products.read")).toBe(true);
		expect(s.hasCapability("products.delete")).toBe(false);
	});

	it.each(OWNER_ONLY_CAPABILITIES)(
		"never grants the owner-only capability %s, even if the session lists it",
		(capability) => {
			const s = createDelegatedScope({
				storeId: "4",
				sessionId: "0196a2b0-0000-7000-8000-000000000001",
				repos: {} as SellerDataRepos,
				identity: { adminId: "a", storeId: "4", issuedAt: "", revision: 1 },
				summary: null,
				capabilities: ["products.read", capability],
			});
			expect(s.hasCapability(capability)).toBe(false);
			expect(s.hasCapability("products.read")).toBe(true);
		},
	);

	it("rejects capability strings outside the typed set", () => {
		const s = scope();
		// @ts-expect-error unknown capability must not type-check
		expect(s.hasCapability("not.a.capability")).toBe(false);
	});
});
