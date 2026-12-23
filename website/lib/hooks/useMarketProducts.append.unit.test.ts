import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
/** @vitest-environment jsdom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fetchMarketTokenPage } from "@/lib/market/fetchMarketPage";
import { mapProduct, type ProductRecord } from "@/lib/market/listFilters";
import type { MarketProductItem } from "@/lib/market/types";
import { queryKeys } from "@/lib/query/keys";
import { useMarketProducts } from "./useMarketProducts";

vi.mock("@/lib/market/fetchMarketPage", () => ({
	fetchMarketTokenPage: vi.fn(),
}));
const viewer = vi.hoisted(() => ({
	status: "signedIn" as "unknown" | "guest" | "signedIn" | "unavailable",
	activeRole: "buyer" as "buyer" | "seller" | null,
}));
vi.mock("./useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7", activeRole: viewer.activeRole }),
}));
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => viewer.status,
}));
vi.mock("@/lib/hooks/useMainTabActivationRefresh", () => ({
	useMainTabActivationRefresh: () => ({ refreshing: false }),
}));

const clients: QueryClient[] = [];
const originalScrollY = Object.getOwnPropertyDescriptor(window, "scrollY");

function record(
	id: number,
	overrides: Partial<ProductRecord> = {},
): ProductRecord {
	return {
		id: String(id),
		name: `商品 ${id}`,
		imageKey: `public/product/${id}/photo.png`,
		priceMin: "100",
		stock: "12",
		seller: { name: "測試賣家", storeId: "seller-1", storeCode: "fresh" },
		hashtags: ["當季"],
		...overrides,
	};
}

function deferred<T>() {
	let resolve!: (value: T) => void;
	const promise = new Promise<T>((resolvePromise) => {
		resolve = resolvePromise;
	});
	return { promise, resolve };
}

function tokenPage(records: ProductRecord[], nextPageToken = "") {
	return {
		products: records.map((item, index) => mapProduct(item, index)),
		nextPageToken,
	};
}

function mountProducts(initialProducts: MarketProductItem[], pageSize: number) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
	});
	clients.push(client);
	const fetchParams = { keyword: "" };
	const wrapper = ({ children }: { children: React.ReactNode }) =>
		React.createElement(QueryClientProvider, { client }, children);
	return renderHook(
		() =>
			useMarketProducts({
				initialProducts,
				initialDone: false,
				initialNextPageToken: "t1",
				pageSize,
				fetchParams,
			}),
		{ wrapper },
	);
}

function expectSameItems(
	actual: MarketProductItem[],
	expected: MarketProductItem[],
) {
	for (const [index, product] of expected.entries()) {
		expect(actual[index]).toBe(product);
	}
}

beforeEach(() => {
	vi.resetAllMocks();
	viewer.status = "signedIn";
	viewer.activeRole = "buyer";
	window.history.replaceState(null, "", "/market/products");
	Object.defineProperty(window, "scrollY", { configurable: true, value: 0 });
});

afterEach(() => {
	cleanup();
	for (const client of clients.splice(0)) client.clear();
	vi.restoreAllMocks();
	if (originalScrollY)
		Object.defineProperty(window, "scrollY", originalScrollY);
});

describe("useMarketProducts append identity", () => {
	it.each([1, 24, 100])(
		"retains %i existing product references while loading and appending",
		async (pageSize) => {
			const initial = Array.from({ length: pageSize }, (_, index) =>
				mapProduct(record(index + 1), index),
			);
			const response = deferred<ProductRecord[]>();
			vi.mocked(fetchMarketTokenPage).mockImplementationOnce(async () =>
				tokenPage(await response.promise, "t2"),
			);
			const { result, rerender } = mountProducts(initial, pageSize);
			const seeded = result.current.products;
			expectSameItems(seeded, initial);
			expect(fetchMarketTokenPage).not.toHaveBeenCalled();

			let append!: Promise<void>;
			act(() => {
				append = result.current.loadMore();
			});
			await waitFor(() => expect(result.current.loading).toBe(true));
			expect(result.current.products).toBe(seeded);
			expectSameItems(result.current.products, initial);
			rerender();
			expect(result.current.products).toBe(seeded);
			expect(fetchMarketTokenPage).toHaveBeenCalledWith({
				fetchParams: { keyword: "" },
				pageSize,
				pageToken: "t1",
				signal: expect.any(AbortSignal),
			});
			const appended = Array.from({ length: pageSize }, (_, index) =>
				record(pageSize + index + 1),
			);
			await act(async () => {
				response.resolve(appended);
				await append;
			});
			await waitFor(() =>
				expect(result.current.products).toHaveLength(pageSize * 2),
			);
			expect(result.current.loading).toBe(false);
			expect(result.current.products).not.toBe(seeded);
			expectSameItems(result.current.products, initial);
			expect(result.current.products.slice(pageSize).map((p) => p.id)).toEqual(
				appended.map((item) => item.id),
			);
			expect(new URLSearchParams(window.location.search).get("after")).toBe(
				"t1",
			);
			expect(result.current.done).toBe(false);
		},
	);
});

describe("useMarketProducts dedupe and authoritative refresh", () => {
	it("deduplicates repeated records across appended pages without cloning surviving products", async () => {
		const initial = [record(1), record(2), record(3)].map(mapProduct);
		vi.mocked(fetchMarketTokenPage)
			.mockResolvedValueOnce(tokenPage([record(3), record(4), record(4)], "t2"))
			.mockResolvedValueOnce(tokenPage([record(4), record(5)]));
		const { result } = mountProducts(initial, 3);
		await act(async () => {
			await result.current.loadMore();
		});
		await waitFor(() =>
			expect(result.current.products.map((item) => item.id)).toEqual([
				"1",
				"2",
				"3",
				"4",
			]),
		);
		expectSameItems(result.current.products, initial);
		const previous = result.current.products;
		await act(async () => {
			await result.current.loadMore();
		});
		await waitFor(() =>
			expect(result.current.products.map((item) => item.id)).toEqual([
				"1",
				"2",
				"3",
				"4",
				"5",
			]),
		);
		expectSameItems(result.current.products, previous);
		expect(result.current.done).toBe(true);
	});

	it("applies changed commerce fields after append and preserves buyer state until accepting fresh presentation", async () => {
		const initial = [
			mapProduct(
				record(1, { isFavorited: true, isRestockSubscribed: true }),
				0,
			),
			mapProduct(record(2), 1),
		];
		const changed = record(1, {
			name: "更新商品名稱",
			priceMin: "180",
			stock: "0",
			favoriteCount: "9",
			isFavorited: false,
			isRestockSubscribed: false,
		});
		vi.mocked(fetchMarketTokenPage)
			.mockResolvedValueOnce(tokenPage([record(3), record(4)], "t2"))
			.mockResolvedValueOnce(tokenPage([record(5), changed], "t2"));
		const { result } = mountProducts(initial, 2);
		await act(async () => {
			await result.current.loadMore();
		});
		await waitFor(() => expect(result.current.products).toHaveLength(4));
		const beforeRefresh = result.current.products;
		Object.defineProperty(window, "scrollY", {
			configurable: true,
			value: 400,
		});
		await act(async () => {
			await result.current.refresh();
		});
		await waitFor(() =>
			expect(result.current.products[0]?.availability).toBe(
				ProductAvailability.OUT_OF_STOCK,
			),
		);
		expect(result.current.products.map((item) => item.id)).toEqual([
			"1",
			"2",
			"3",
			"4",
		]);
		expect(result.current.products[0]).not.toBe(beforeRefresh[0]);
		expect(result.current.products[0]).toMatchObject({
			name: initial[0]?.name,
			priceValue: 180,
			availability: ProductAvailability.OUT_OF_STOCK,
			favoriteCount: 9,
			isFavorited: true,
		});
		for (let index = 1; index < beforeRefresh.length; index++) {
			expect(result.current.products[index]).toBe(beforeRefresh[index]);
		}
		expect(result.current.hasPendingFresh).toBe(true);
		expect(result.current.pendingNewCount).toBe(1);
		const scrollTo = vi.spyOn(window, "scrollTo").mockImplementation(() => {});
		await act(async () => {
			result.current.applyPendingFresh();
		});
		await waitFor(() =>
			expect(result.current.products.map((item) => item.id)).toEqual([
				"5",
				"1",
			]),
		);
		expect(result.current.products[1]).toMatchObject({
			name: "更新商品名稱",
			priceValue: 180,
			availability: ProductAvailability.OUT_OF_STOCK,
			isFavorited: true,
		});
		expect(result.current.hasPendingFresh).toBe(false);
		expect(result.current.pendingNewCount).toBe(0);
		expect(scrollTo).toHaveBeenCalledWith({ top: 0, behavior: "auto" });
	});
});

function mountWith(options: Partial<Parameters<typeof useMarketProducts>[0]>) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
	});
	clients.push(client);
	const wrapper = ({ children }: { children: React.ReactNode }) =>
		React.createElement(QueryClientProvider, { client }, children);
	return renderHook(
		() =>
			useMarketProducts({
				initialProducts: [],
				initialDone: false,
				pageSize: 2,
				fetchParams: { keyword: "" },
				...options,
			}),
		{ wrapper },
	);
}

describe("useMarketProducts token list state", () => {
	it("continues a restored snapshot from its saved next page token", async () => {
		const restored = [record(1), record(2)].map(mapProduct);
		vi.mocked(fetchMarketTokenPage).mockResolvedValueOnce(
			tokenPage([record(3)]),
		);
		const { result } = mountWith({
			restoredSnapshot: {
				version: 3,
				key: "/market/products",
				products: restored,
				nextPageToken: "saved-next",
				originToken: "",
				scrollY: 0,
				savedAt: Date.now(),
			},
		});
		expect(result.current.done).toBe(false);
		await act(async () => {
			await result.current.loadMore();
		});
		expect(vi.mocked(fetchMarketTokenPage).mock.calls[0]?.[0].pageToken).toBe(
			"saved-next",
		);
		await waitFor(() =>
			expect(result.current.products.map((item) => item.id)).toEqual([
				"1",
				"2",
				"3",
			]),
		);
	});

	it("starts from the URL token instead of the server-rendered first segment", async () => {
		vi.mocked(fetchMarketTokenPage).mockResolvedValueOnce(
			tokenPage([record(7)], "next-after-7"),
		);
		const { result } = mountWith({
			initialProducts: [record(1)].map(mapProduct),
			initialNextPageToken: "t1",
			originToken: "seg-7",
		});
		await waitFor(() =>
			expect(result.current.products.map((item) => item.id)).toEqual(["7"]),
		);
		expect(vi.mocked(fetchMarketTokenPage).mock.calls[0]?.[0].pageToken).toBe(
			"seg-7",
		);
		expect(result.current.nextPageToken).toBe("next-after-7");
	});

	it("reports a failed URL token so the list can fall back to the first segment", async () => {
		vi.mocked(fetchMarketTokenPage).mockRejectedValueOnce(new Error("expired"));
		const { result } = mountWith({ originToken: "expired-token" });
		await waitFor(() => expect(result.current.originFailed).toBe(true));
	});
});

describe("useMarketProducts followed-stores gate", () => {
	const follow = { keyword: "", followedStores: true };

	it.each([
		["unknown", "buyer", "checking"],
		["guest", null, "guest"],
		["unavailable", null, "unavailable"],
		["signedIn", "seller", "switchRole"],
	] as const)(
		"does not request the timeline when the viewer is %s/%s",
		async (status, role, gate) => {
			viewer.status = status;
			viewer.activeRole = role;
			const { result } = mountWith({ fetchParams: follow });
			await act(async () => {
				await Promise.resolve();
			});
			expect(fetchMarketTokenPage).not.toHaveBeenCalled();
			expect(result.current.followGate).toBe(gate);
			expect(result.current.initialLoading).toBe(false);
		},
	);

	it("requests the timeline for a signed-in buyer and reports a failure apart from an empty list", async () => {
		vi.mocked(fetchMarketTokenPage).mockRejectedValueOnce(new Error("down"));
		const { result } = mountWith({ fetchParams: follow });
		await waitFor(() => expect(result.current.failed).toBe(true));
		expect(result.current.followGate).toBe("ready");
	});
});

describe("useMarketProducts list total", () => {
	const total = { size: 40, isLowerBound: false };

	it("keeps the first page total while more pages load", async () => {
		vi.mocked(fetchMarketTokenPage)
			.mockResolvedValueOnce({ ...tokenPage([record(1)], "t2"), total })
			.mockResolvedValueOnce({ ...tokenPage([record(2)]), total });
		const { result } = mountWith({});
		await waitFor(() => expect(result.current.products).toHaveLength(1));
		expect(result.current.total).toEqual(total);
		await act(async () => {
			await result.current.loadMore();
		});
		await waitFor(() => expect(result.current.products).toHaveLength(2));
		expect(result.current.total).toEqual(total);
	});

	it("takes the total from the server seed and from a restored snapshot", () => {
		const seeded = mountWith({
			initialProducts: [record(1)].map(mapProduct),
			initialNextPageToken: "n",
			initialTotal: total,
		});
		expect(seeded.result.current.total).toEqual(total);
		const restored = mountWith({
			restoredSnapshot: {
				version: 3,
				key: "/market/products",
				products: [record(1)].map(mapProduct),
				nextPageToken: "",
				originToken: "",
				scrollY: 0,
				savedAt: Date.now(),
				total: { size: 12, isLowerBound: false },
			},
		});
		expect(restored.result.current.total).toEqual({
			size: 12,
			isLowerBound: false,
		});
	});

	it("reports no total rather than the loaded count when none was returned", () => {
		const { result } = mountWith({
			initialProducts: [record(1)].map(mapProduct),
		});
		expect(result.current.products).toHaveLength(1);
		expect(result.current.total).toBeUndefined();
	});

	it("takes the refreshed total even while new cards wait to be applied", async () => {
		Object.defineProperty(window, "scrollY", {
			configurable: true,
			value: 500,
		});
		vi.mocked(fetchMarketTokenPage).mockResolvedValueOnce({
			...tokenPage([record(2), record(1)]),
			total: { size: 41, isLowerBound: false },
		});
		const { result } = mountWith({
			initialProducts: [record(1)].map(mapProduct),
			initialDone: true,
			initialTotal: total,
		});
		await act(async () => {
			await result.current.refresh();
		});
		await waitFor(() => expect(result.current.total?.size).toBe(41));
		expect(result.current.hasPendingFresh).toBe(true);
	});

	it("refetches the filter options when the list refreshes itself", async () => {
		vi.mocked(fetchMarketTokenPage).mockResolvedValueOnce({
			...tokenPage([record(1)]),
			total: { size: 41, isLowerBound: false },
		});
		const { result } = mountWith({
			initialProducts: [record(1)].map(mapProduct),
			initialDone: true,
			initialTotal: total,
		});
		const client = clients.at(-1);
		const optionsKey = queryKeys.products.filterOptions({ query: "茶" });
		client?.setQueryData(optionsKey, { onSaleCount: 1 });
		expect(client?.getQueryState(optionsKey)?.isInvalidated).toBe(false);
		await act(async () => {
			await result.current.refresh();
		});
		expect(client?.getQueryState(optionsKey)?.isInvalidated).toBe(true);
	});
});
