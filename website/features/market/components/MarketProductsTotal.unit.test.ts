/** @vitest-environment jsdom */

import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";
import { useMarketProducts } from "@/lib/hooks/useMarketProducts";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import MarketProductsList from "./MarketProductsList";

vi.mock("@/lib/hooks/useMarketProducts", () => ({
	useMarketProducts: vi.fn(),
}));
vi.mock("@/lib/state/use-login-required-overlay", () => ({
	useLoginRequiredOverlay: () => vi.fn(),
}));
vi.mock("@/lib/analytics/events", () => ({ trackViewItemList: vi.fn() }));
vi.mock("@/components/shared/EmptyStatePanel", () => ({ default: () => null }));
vi.mock("@/components/shared/MasonryGrid", () => ({ default: () => null }));

function show(
	state: Partial<ReturnType<typeof useMarketProducts>>,
	props: { isFollowMode?: boolean } = {},
) {
	vi.mocked(useMarketProducts).mockReturnValue({
		products: [],
		nextPageToken: "",
		total: undefined,
		originFailed: false,
		done: true,
		loading: false,
		initialLoading: false,
		failed: false,
		retry: vi.fn(),
		followGate: "ready",
		refreshing: false,
		hasPendingFresh: false,
		pendingNewCount: 0,
		applyPendingFresh: vi.fn(),
		refresh: vi.fn(),
		loadMore: vi.fn(),
		...state,
	} as ReturnType<typeof useMarketProducts>);
	return render(
		React.createElement(MarketProductsList, {
			products: [],
			sortLinks: [],
			currentSort: "推薦",
			fetchParams: { keyword: "" },
			pageSize: 24,
			initialDone: true,
			...props,
		}),
		{ wrapper: IntlTestWrapper },
	);
}

beforeEach(() => {
	vi.clearAllMocks();
	window.sessionStorage.clear();
});
afterEach(cleanup);

describe("market list heading count", () => {
	it("shows the response total", () => {
		show({ total: { size: 37, isLowerBound: false } });
		expect(screen.getByText("共 37 件商品")).toBeTruthy();
	});

	it("says more than the returned cap for a lower bound", () => {
		show({ total: { size: 1000, isLowerBound: true } });
		expect(screen.getByText("超過 1,000 件商品")).toBeTruthy();
	});

	it("shows no number without a total", () => {
		show({});
		expect(screen.queryByText(/件商品$/)).toBeNull();
	});

	it("keeps the follow tab heading", () => {
		show({ total: { size: 3, isLowerBound: false } }, { isFollowMode: true });
		expect(screen.getByText("追蹤商家的商品")).toBeTruthy();
		expect(screen.queryByText("共 3 件商品")).toBeNull();
	});

	it("saves the total with the list snapshot", () => {
		const view = show({
			products: [{ id: "p1" }] as never,
			total: { size: 37, isLowerBound: false },
		});
		const link = document.createElement("a");
		link.setAttribute("href", "/products/p1");
		view.container.appendChild(link);
		link.dispatchEvent(
			new MouseEvent("click", { bubbles: true, cancelable: false }),
		);
		expect(
			window.sessionStorage.getItem(LOCAL_PRIVATE_KEYS.marketListSnapshot.key),
		).toContain('"total":{"size":37,"isLowerBound":false}');
	});
});
