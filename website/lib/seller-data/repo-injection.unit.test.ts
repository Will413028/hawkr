import { afterEach, describe, expect, it, vi } from "vitest";
import {
	DelegatedRuntimeTransportError,
	enterDelegatedRuntime,
} from "@/lib/api/delegated-runtime";
import { uploadImageFile } from "@/lib/media/upload";
import { createSellerPostRepo, fetchMyStore } from "@/lib/seller/repo";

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
	[
		"fetchSellerPosts",
		() => createSellerPostRepo().fetchSellerPosts(undefined, { pageSize: 50 }),
	],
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
	it("讀取類送得出請求，打的是賣家的 Connect 服務", async () => {
		const { fetchSpy, urls } = stubBrowserFetch({});
		await expect(fetchMyStore()).resolves.toBeDefined();
		expect(fetchSpy).toHaveBeenCalledTimes(1);
		expect(urls[0]).toContain("SellerAppService/GetMyStore");
		expect(urls[0]).not.toContain("/adm/");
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
