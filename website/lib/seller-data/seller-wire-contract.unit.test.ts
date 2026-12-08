import { afterEach, describe, expect, it, vi } from "vitest";

const calls: Array<{
	method: string;
	path: string;
	query: string;
	body: unknown;
}> = [];

function stubBrowserFetch(payloads: unknown[]) {
	let index = 0;
	const fetchSpy = vi.fn(async (url: string, init: RequestInit) => {
		const parsed = new URL(url, "https://local.invalid");
		calls.push({
			method: String(init.method ?? "GET"),
			path: parsed.pathname,
			query: parsed.search,
			body: init.body ? JSON.parse(String(init.body)) : undefined,
		});
		const payload = payloads[index] ?? { code: 0, data: {} };
		index += 1;
		return new Response(JSON.stringify(payload), {
			status: 200,
			headers: { "content-type": "application/json" },
		});
	});
	vi.stubGlobal("window", {
		location: { pathname: "/seller-center" },
	});
	vi.stubGlobal("fetch", fetchSpy);
	return fetchSpy;
}

afterEach(() => {
	calls.length = 0;
	vi.unstubAllGlobals();
});

describe("賣家 REST 流程的請求形狀不得改變", () => {
	it("建商品 / 編商品 / 上下架", async () => {
		stubBrowserFetch([{ code: 0, data: { id: 7 } }, { code: 0 }, { code: 0 }]);
		const { createProduct, updateProduct, updateProductStatus } = await import(
			"@/lib/products/seller-repo"
		);

		await createProduct({ name: "高山蜜梨", idempotencyKey: "k-1" });
		await updateProduct("2698", {
			name: "高山蜜梨禮盒",
			idempotencyKey: "k-2",
		});
		await updateProductStatus("2698", "4004");

		expect(calls).toEqual([
			{
				method: "POST",
				path: "/api/v1/app/products",
				query: "",
				body: { idempotencyKey: "k-1", name: "高山蜜梨" },
			},
			{
				method: "PUT",
				path: "/api/v1/app/products/2698",
				query: "",
				body: { idempotencyKey: "k-2", name: "高山蜜梨禮盒" },
			},
			{
				method: "PUT",
				path: "/api/v1/app/products/2698/status",
				query: "",
				body: { status: "4004" },
			},
		]);
	});
});
