import { afterEach, describe, expect, it, vi } from "vitest";
import type { ApiEnvelope } from "@/lib/api/client";
import type { RepoFetcher } from "@/lib/api/delegated";
import {
	DelegatedRuntimeTransportError,
	enterDelegatedRuntime,
} from "@/lib/api/delegated-runtime";
import { createMediaUploadRepo, uploadImageFile } from "@/lib/media/upload";
import { createOrderRepo, fetchOrders } from "@/lib/orders/repo";
import { fetchMyStore, fetchSellerPosts } from "@/lib/seller/repo";

const release: (() => void)[] = [];

function stubBrowserFetch(envelope: unknown = { code: 0, data: null }) {
	const urls: string[] = [];
	const fetchSpy = vi.fn(async (url: string) => {
		urls.push(String(url));
		return new Response(JSON.stringify(envelope), {
			status: 200,
			headers: { "content-type": "application/json" },
		});
	});
	vi.stubGlobal("window", {
		location: { pathname: "/seller-center" },
	});
	vi.stubGlobal("fetch", fetchSpy);
	return { fetchSpy, urls };
}

function enterDelegated() {
	release.push(enterDelegatedRuntime());
}

afterEach(() => {
	while (release.length > 0) release.pop()?.();
	vi.unstubAllGlobals();
});

const sellerEntryPoints: ReadonlyArray<[string, () => Promise<unknown>]> = [
	["fetchMyStore", () => fetchMyStore()],
	["fetchSellerPosts", () => fetchSellerPosts(undefined, { pageSize: 50 })],
	["fetchOrders", () => fetchOrders({ view: "seller" })],
	[
		"uploadImageFile",
		() =>
			uploadImageFile(
				new File([new Uint8Array([1])], "a.png", { type: "image/png" }),
				undefined,
				{ compress: false },
			),
	],
];

describe("① 代行執行期：未切換的賣家資料層必須壞掉", () => {
	for (const [name, call] of sellerEntryPoints) {
		it(`${name} throws and never reaches the network`, async () => {
			const { fetchSpy } = stubBrowserFetch();
			enterDelegated();
			await expect(call()).rejects.toBeInstanceOf(
				DelegatedRuntimeTransportError,
			);
			expect(fetchSpy).not.toHaveBeenCalled();
		});
	}
});

describe("② 賣家路徑：同一批函式一個都不能 throw", () => {
	it("讀取類全部送得出請求，且打的是 /app/*", async () => {
		const { fetchSpy, urls } = stubBrowserFetch({
			code: 0,
			data: { records: [] },
		});
		await expect(fetchOrders({ view: "seller" })).resolves.toBeDefined();
		expect(fetchSpy).toHaveBeenCalledTimes(1);
		expect(urls.every((url) => url.includes("/app/"))).toBe(true);
		expect(urls.some((url) => url.includes("/adm/"))).toBe(false);
	});

	it("媒體上傳送出 BeginUpload（回應缺欄才失敗，不是被護欄擋下）", async () => {
		const { urls } = stubBrowserFetch({ code: 0, data: {} });
		const error = await uploadImageFile(
			new File([new Uint8Array([1])], "a.png", { type: "image/png" }),
			undefined,
			{ compress: false },
		).catch((e) => e);
		expect(error).not.toBeInstanceOf(DelegatedRuntimeTransportError);
		expect(urls[0]).toContain("MediaAppService/BeginUpload");
	});
});

describe("③ 注入的 fetcher：代行執行期照常運作", () => {
	function recordingFetcher() {
		const seen: Array<{ path: string; method: string }> = [];
		const fetcher = (async <T>(
			path: string,
			opts: { method?: string } = {},
		) => {
			seen.push({ path, method: opts.method ?? "GET" });
			return { code: 0, data: {} as T } satisfies ApiEnvelope<T>;
		}) as RepoFetcher;
		return { seen, fetcher };
	}

	it("資源工廠都吃得到注入的 root，且不經過賣家傳輸層", async () => {
		const { fetchSpy } = stubBrowserFetch();
		enterDelegated();
		const { seen, fetcher } = recordingFetcher();

		await createOrderRepo(fetcher, { root: "/orders" }).fetchOrders({});
		await createMediaUploadRepo(fetcher, { root: "/media/upload_sessions" })
			.uploadImageFile(
				new File([new Uint8Array([1])], "a.png", { type: "image/png" }),
				undefined,
				{ compress: false },
			)
			.catch(() => undefined);

		expect(seen.map((call) => call.path)).toEqual([
			"/orders?page=1&page_size=20",
			"/media/upload_sessions",
		]);
		expect(fetchSpy).not.toHaveBeenCalled();
	});

	it("工廠不帶 root 時等於賣家路徑（預設值就是既有端點）", async () => {
		const { seen, fetcher } = recordingFetcher();
		await createOrderRepo(fetcher).fetchOrderStatusCounts();
		expect(seen.map((call) => call.path)).toEqual([
			"/app/orders/status_counts",
		]);
	});
});
