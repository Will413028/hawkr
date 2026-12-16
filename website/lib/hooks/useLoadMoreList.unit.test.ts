/** @vitest-environment jsdom */

import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useLoadMoreList } from "./useLoadMoreList";

type Item = { id: string };

function page(ids: string[], nextPageToken: string) {
	return { items: ids.map((id) => ({ id })), nextPageToken };
}

describe("useLoadMoreList", () => {
	beforeEach(() => {
		window.history.replaceState(null, "", "/sellers/1001");
	});
	afterEach(() => {
		cleanup();
		vi.restoreAllMocks();
	});

	it("載入更多帶上一段的 next_page_token，接在後面，URL 記下這一段的 token", async () => {
		const fetchPage = vi.fn(async (token: string) =>
			token === "t2" ? page(["c", "d"], "") : page([], ""),
		);
		const { result } = renderHook(() =>
			useLoadMoreList<Item>({ initial: page(["a", "b"], "t2"), fetchPage }),
		);
		expect(result.current.items.map((i) => i.id)).toEqual(["a", "b"]);
		expect(result.current.hasMore).toBe(true);

		await act(() => result.current.loadMore());

		expect(fetchPage).toHaveBeenCalledWith("t2", expect.any(AbortSignal));
		expect(result.current.items.map((i) => i.id)).toEqual(["a", "b", "c", "d"]);
		expect(result.current.hasMore).toBe(false);
		expect(new URLSearchParams(window.location.search).get("after")).toBe("t2");
	});

	it("URL 帶 token 時從那一段開始，不用伺服器產生的第一段", async () => {
		window.history.replaceState(null, "", "/sellers/1001?after=t5");
		const fetchPage = vi.fn(async () => page(["x"], "t6"));
		const { result } = renderHook(() =>
			useLoadMoreList<Item>({ initial: page(["a"], "t2"), fetchPage }),
		);
		await waitFor(() =>
			expect(result.current.items.map((i) => i.id)).toEqual(["x"]),
		);
		expect(fetchPage).toHaveBeenCalledWith("t5", expect.any(AbortSignal));
		expect(result.current.hasMore).toBe(true);
	});

	it("載入失敗保留已載入的商品並回報錯誤", async () => {
		const fetchPage = vi.fn(async () => {
			throw new Error("down");
		});
		const { result } = renderHook(() =>
			useLoadMoreList<Item>({ initial: page(["a"], "t2"), fetchPage }),
		);
		await act(() => result.current.loadMore());
		expect(result.current.items.map((i) => i.id)).toEqual(["a"]);
		expect(result.current.error).toBe(true);
		expect(result.current.hasMore).toBe(true);
	});

	it("還原失敗時清掉 token、回到伺服器產生的第一段", async () => {
		window.history.replaceState(null, "", "/sellers/1001?after=stale");
		const fetchPage = vi.fn(async () => {
			throw new Error("invalid token");
		});
		const { result } = renderHook(() =>
			useLoadMoreList<Item>({ initial: page(["a"], "t2"), fetchPage }),
		);
		await waitFor(() => expect(fetchPage).toHaveBeenCalled());
		await waitFor(() => expect(result.current.loading).toBe(false));
		expect(result.current.items.map((i) => i.id)).toEqual(["a"]);
		expect(result.current.error).toBe(false);
		expect(result.current.restored).toBe(false);
		expect(window.location.search).toBe("");
	});

	it("從 token 還原的列表可以回到第一段", async () => {
		window.history.replaceState(null, "", "/sellers/1001?after=t5");
		const fetchPage = vi.fn(async () => page(["x"], ""));
		const { result } = renderHook(() =>
			useLoadMoreList<Item>({ initial: page(["a"], "t2"), fetchPage }),
		);
		await waitFor(() => expect(result.current.restored).toBe(true));
		act(() => result.current.restart());
		expect(result.current.items.map((i) => i.id)).toEqual(["a"]);
		expect(result.current.hasMore).toBe(true);
		expect(result.current.restored).toBe(false);
		expect(window.location.search).toBe("");
	});

	it("伺服器重新產生第一段時換成新的資料", () => {
		const fetchPage = vi.fn();
		const { result, rerender } = renderHook(
			({ initial }) => useLoadMoreList<Item>({ initial, fetchPage }),
			{ initialProps: { initial: page(["a"], "t2") } },
		);
		rerender({ initial: page(["b"], "") });
		expect(result.current.items.map((i) => i.id)).toEqual(["b"]);
		expect(result.current.hasMore).toBe(false);
	});
});
