/** @vitest-environment jsdom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook } from "@testing-library/react";
import * as React from "react";
import { describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	canRead: false,
	list: vi.fn(),
	count: vi.fn(),
}));

vi.mock("./useQueryIdentity", () => ({
	useQueryIdentity: () => ({ activeRole: "seller" }),
}));
vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => ({
		keys: { products: (params?: unknown) => ["products", params] },
		canRead: () => mocks.canRead,
	}),
	useProductRepo: () => ({ list: mocks.list, count: mocks.count }),
}));

import {
	useMyProductCount,
	useMyProductKpi,
	useMyProducts,
} from "./useSellerProducts";

function wrapper({ children }: { children: React.ReactNode }) {
	return React.createElement(
		QueryClientProvider,
		{ client: new QueryClient() },
		children,
	);
}

describe("useMyProducts loading", () => {
	it("is not loading when the read capability is missing and the query never runs", () => {
		mocks.canRead = false;
		const { result } = renderHook(() => useMyProducts({}), { wrapper });
		expect(result.current.loading).toBe(false);
		expect(result.current.products).toEqual([]);
		expect(mocks.list).not.toHaveBeenCalled();
	});

	it("is loading while the first page is in flight", () => {
		mocks.canRead = true;
		mocks.list.mockReturnValue(new Promise(() => undefined));
		const { result } = renderHook(() => useMyProducts({}), { wrapper });
		expect(result.current.loading).toBe(true);
	});
});

describe("count and kpi loading", () => {
	it("are not loading when the query is disabled by the read capability", () => {
		mocks.canRead = false;
		const count = renderHook(() => useMyProductCount(), { wrapper });
		const kpi = renderHook(() => useMyProductKpi(), { wrapper });
		expect(count.result.current.loading).toBe(false);
		expect(count.result.current.data).toBeNull();
		expect(kpi.result.current.loading).toBe(false);
		expect(kpi.result.current.data).toBeNull();
		expect(mocks.count).not.toHaveBeenCalled();
	});

	it("are not loading when the caller passes enabled false", () => {
		mocks.canRead = true;
		const count = renderHook(() => useMyProductCount({}, { enabled: false }), {
			wrapper,
		});
		const kpi = renderHook(() => useMyProductKpi({ enabled: false }), {
			wrapper,
		});
		expect(count.result.current.loading).toBe(false);
		expect(kpi.result.current.loading).toBe(false);
	});

	it("are loading while an enabled request is in flight", () => {
		mocks.canRead = true;
		mocks.count.mockReturnValue(new Promise(() => undefined));
		const count = renderHook(() => useMyProductCount(), { wrapper });
		const kpi = renderHook(() => useMyProductKpi(), { wrapper });
		expect(count.result.current.loading).toBe(true);
		expect(kpi.result.current.loading).toBe(true);
	});
});
