import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
/** @vitest-environment jsdom */

import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import HomeCompactNewArrivals from "@/features/home/components/HomeCompactNewArrivals";
import { trackSelectItem } from "@/lib/analytics/events";
import { useMarketProducts } from "@/lib/hooks/useMarketProducts";
import {
	MARKET_LIST_SNAPSHOT_VERSION,
	saveMarketListSnapshot,
} from "@/lib/market/listSnapshot";
import type { MarketProductItem } from "@/lib/market/types";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import MarketProductsList from "./MarketProductsList";

const { imageRender, imagePolicy } = vi.hoisted(() => ({
	imageRender: vi.fn(),
	imagePolicy: vi.fn(),
}));
vi.mock("@/lib/hooks/useMarketProducts", () => ({
	useMarketProducts: vi.fn(),
}));
const hydration = vi.hoisted(() => ({ clientRender: true }));
vi.mock("@/lib/hooks/useHydrationSafeClientRender", () => ({
	useHydrationSafeClientRender: () => hydration.clientRender,
}));
vi.mock("@/lib/analytics/events", () => ({
	trackSelectItem: vi.fn(),
	trackViewItemList: vi.fn(),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({
		scroll: _scroll,
		...props
	}: React.AnchorHTMLAttributes<HTMLAnchorElement> & { scroll?: boolean }) =>
		React.createElement("a", props),
}));
vi.mock("@/components/shared/AppImage", () => ({
	default: (props: { alt: string }) => {
		imageRender(props.alt);
		imagePolicy(props);
		return null;
	},
}));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/EmptyStatePanel", () => ({
	default: ({ title }: { title: string }) => title,
}));
vi.mock("@/components/shared/FavoriteButton", () => ({
	default: (props: { initialFavorited?: boolean }) =>
		React.createElement(
			"button",
			{ type: "button", "aria-pressed": Boolean(props.initialFavorited) },
			"收藏",
		),
}));
vi.mock("@/components/shared/RestockNotifyButton", () => ({
	default: () => React.createElement("button", { type: "button" }, "通知補貨"),
}));
vi.mock("@/components/shared/AddToCartButton", () => ({
	default: (props: {
		children: React.ReactNode;
		disabled: boolean;
		ariaLabel: string;
	}) =>
		React.createElement(
			"button",
			{
				type: "button",
				disabled: props.disabled,
				"aria-label": props.ariaLabel,
			},
			props.children,
		),
}));

function product(index: number): MarketProductItem {
	return {
		id: String(index),
		name: `商品 ${index}`,
		image: "/test.jpg",
		sellerName: "測試賣家",
		price: "$100",
		priceValue: 100,
		isOnSale: false,
		rating: null,
		reviews: 0,
		href: `/products/${index}`,
		salesCount: 0,
		availability: ProductAvailability.IN_STOCK,
	};
}
const fetchParams = { keyword: "" };
const sortLinks = [{ value: "推薦", label: "推薦", href: "/market/products" }];
const loadMore = vi.fn();
let products: MarketProductItem[];
let loading: boolean;
let initialLoading: boolean;
const listState = vi.hoisted(() => ({
	failed: false,
	retry: vi.fn(),
	followGate: "ready" as
		| "checking"
		| "guest"
		| "unavailable"
		| "switchRole"
		| "ready",
}));
const loginOverlay = vi.hoisted(() => ({ open: vi.fn() }));
vi.mock("@/lib/state/use-login-required-overlay", () => ({
	useLoginRequiredOverlay: () => loginOverlay.open,
}));

function list() {
	return React.createElement(MarketProductsList, {
		products,
		fetchParams,
		sortLinks,
		currentSort: "推薦",
		pageSize: 24,
		initialDone: false,
	});
}

beforeEach(() => {
	vi.clearAllMocks();
	window.sessionStorage.clear();
	products = Array.from({ length: 24 }, (_, index) => product(index));
	loading = false;
	initialLoading = false;
	vi.mocked(useMarketProducts).mockImplementation(
		() =>
			({
				products,
				nextPageToken: "t2",
				total: undefined,
				originFailed: false,
				failed: listState.failed,
				retry: listState.retry,
				followGate: listState.followGate,
				done: false,
				loading,
				initialLoading,
				loadMore,
				refreshing: false,
				hasPendingFresh: false,
				pendingNewCount: 0,
				applyPendingFresh: vi.fn(),
				refresh: vi.fn(),
			}) as ReturnType<typeof useMarketProducts>,
	);
	vi.stubGlobal(
		"IntersectionObserver",
		class {
			observe() {}
			unobserve() {}
			disconnect() {}
		},
	);
	vi.stubGlobal(
		"ResizeObserver",
		class {
			observe() {}
			disconnect() {}
		},
	);
	vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(1000);
	vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(300);
	const original = window.getComputedStyle;
	vi.spyOn(window, "getComputedStyle").mockImplementation((element, pseudo) => {
		const styles = original(element, pseudo);
		if (element.hasAttribute("data-masonry-probe")) {
			Object.defineProperty(styles, "gridTemplateColumns", {
				value: "240px 240px 240px 240px",
			});
			Object.defineProperty(styles, "columnGap", { value: "12px" });
		}
		return styles;
	});
});
afterEach(() => {
	listState.failed = false;
	listState.followGate = "ready";
	hydration.clientRender = true;
	cleanup();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

describe("product list append render isolation", () => {
	it("keeps one critical image and a small eager row, while appended cards stay lazy", () => {
		const view = render(list(), { wrapper: IntlTestWrapper });
		const initial = imagePolicy.mock.calls.map(([props]) => props);
		expect(initial.filter((props) => props.priority)).toHaveLength(1);
		expect(initial[0]).toMatchObject({ alt: "商品 0", priority: true });
		expect(
			initial.slice(1, 4).every((props) => props.loading === "eager"),
		).toBe(true);
		expect(initial.slice(4).every((props) => props.loading === "lazy")).toBe(
			true,
		);
		imagePolicy.mockClear();
		products = [...products, product(24), product(25)];
		view.rerender(list());
		expect(imagePolicy.mock.calls.map(([props]) => props.alt)).toEqual([
			"商品 24",
			"商品 25",
		]);
		expect(
			imagePolicy.mock.calls.every(
				([props]) => props.loading === "lazy" && !props.priority,
			),
		).toBe(true);
		expect(
			screen.getByRole("link", { name: "查看商品：商品 25" }),
		).toBeTruthy();
	});

	it("renders lower home shelf content with lazy images and no critical preload", () => {
		render(React.createElement(HomeCompactNewArrivals, { products }), {
			wrapper: IntlTestWrapper,
		});
		expect(imagePolicy.mock.calls).toHaveLength(24);
		expect(
			imagePolicy.mock.calls.every(
				([props]) => props.loading === "lazy" && !props.priority,
			),
		).toBe(true);
		expect(
			screen.getByRole("link", { name: "查看商品：商品 23" }),
		).toBeTruthy();
	});

	it("shows a product-only skeleton until the initial filtered data arrives", () => {
		products = [];
		initialLoading = true;
		loading = true;
		const view = render(list(), { wrapper: IntlTestWrapper });
		expect(screen.getByRole("status", { name: "商品載入中" })).toBeTruthy();
		expect(
			view.container.querySelector(".route-loading-skeleton__story-row"),
		).toBeNull();
		products = [product(0)];
		initialLoading = false;
		loading = false;
		view.rerender(list());
		expect(screen.queryByRole("status", { name: "商品載入中" })).toBeNull();
		expect(screen.getByRole("link", { name: "查看商品：商品 0" })).toBeTruthy();
	});

	it.each([1, 24, 100])(
		"keeps %i existing cards idle through loading, append and masonry reflow",
		(count) => {
			products = Array.from({ length: count }, (_, index) => product(index));
			const view = render(list(), { wrapper: IntlTestWrapper });
			const cards = Array.from(view.container.querySelectorAll("article"));
			imageRender.mockClear();
			loading = true;
			view.rerender(list());
			const loadingRenders = imageRender.mock.calls.length;
			imageRender.mockClear();
			products = [
				...products,
				...Array.from({ length: 24 }, (_, index) => product(count + index)),
			];
			loading = false;
			view.rerender(list());
			const oldRenders = imageRender.mock.calls.filter(
				([name]) => Number(name.split(" ")[1]) < count,
			).length;
			const newRenders = imageRender.mock.calls.length - oldRenders;
			imageRender.mockClear();
			act(() => window.dispatchEvent(new Event("resize")));
			const resizeRenders = imageRender.mock.calls.length;
			console.info(
				JSON.stringify({
					count,
					appended: 24,
					loadingRenders,
					oldRenders,
					newRenders,
					resizeRenders,
				}),
			);
			expect(loadingRenders).toBe(0);
			expect(oldRenders).toBe(0);
			expect(newRenders).toBe(24);
			expect(resizeRenders).toBe(0);
			expect(view.container.querySelectorAll("article")).toHaveLength(
				count + 24,
			);
			cards.forEach((card, index) => {
				expect(view.container.querySelectorAll("article")[index]).toBe(card);
			});
		},
	);

	it("still updates refreshed business data on the affected card only", () => {
		const view = render(list(), { wrapper: IntlTestWrapper });
		imageRender.mockClear();
		products = products.map((item, index) =>
			index === 1
				? {
						...item,
						name: "更新商品",
						price: "$80",
						priceValue: 80,
						availability: ProductAvailability.OUT_OF_STOCK,
						isFavorited: true,
						href: "/products/updated",
					}
				: item,
		);
		view.rerender(list());
		expect(imageRender.mock.calls).toEqual([["更新商品"]]);
		expect(screen.getByText("$80")).toBeDefined();
		expect(screen.getByRole("button", { name: "通知補貨" })).toBeDefined();
		expect(
			screen
				.getAllByRole("button", { name: "收藏" })[1]
				.getAttribute("aria-pressed"),
		).toBe("true");
		expect(
			screen
				.getByRole("link", { name: "查看商品：更新商品" })
				.getAttribute("href"),
		).toBe("/products/updated");
	});

	it("keeps home rail context stable on append but updates analytics when its title changes", () => {
		const view = render(
			React.createElement(HomeCompactNewArrivals, { products }),
			{ wrapper: IntlTestWrapper },
		);
		imageRender.mockClear();
		products = [...products, product(24)];
		view.rerender(React.createElement(HomeCompactNewArrivals, { products }));
		expect(imageRender.mock.calls).toEqual([["商品 24"]]);
		view.rerender(
			React.createElement(HomeCompactNewArrivals, {
				products,
				title: "當季推薦",
			}),
		);
		const link = screen.getByRole("link", { name: "查看商品：商品 0" });
		document.addEventListener("click", (event) => event.preventDefault(), {
			once: true,
		});
		fireEvent.click(link);
		expect(trackSelectItem).toHaveBeenLastCalledWith(
			products[0],
			{ listId: "home_new_arrivals", listName: "當季推薦" },
			0,
		);
	});
});

describe("follow tab", () => {
	it("hides the sort links on the followed-stores timeline", () => {
		render(
			React.createElement(MarketProductsList, {
				products,
				fetchParams: { keyword: "", followedStores: true },
				sortLinks,
				currentSort: "推薦",
				isFollowMode: true,
				pageSize: 24,
				initialDone: false,
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(screen.queryByRole("navigation", { name: "排序" })).toBeNull();
	});

	it("shows the sort links on the public list", () => {
		render(list(), { wrapper: IntlTestWrapper });
		expect(screen.getByRole("navigation", { name: "排序" })).toBeTruthy();
	});
});

describe("list origin token", () => {
	function lastOptions() {
		return vi.mocked(useMarketProducts).mock.calls.at(-1)?.[0];
	}

	it("restores a snapshot from the token its products started at, not the URL token", () => {
		window.history.replaceState(null, "", "/market/products?after=t2");
		saveMarketListSnapshot({
			version: MARKET_LIST_SNAPSHOT_VERSION,
			key: "/market/products?after=t2",
			products,
			nextPageToken: "t3",
			originToken: "",
			scrollY: 0,
		});
		render(list(), { wrapper: IntlTestWrapper });
		expect(lastOptions()?.restoredSnapshot?.nextPageToken).toBe("t3");
		expect(lastOptions()?.originToken).toBe("");
	});

	it("takes the snapshot's own origin token after a hydration render", () => {
		hydration.clientRender = false;
		window.history.replaceState(null, "", "/market/products?after=t2");
		saveMarketListSnapshot({
			version: MARKET_LIST_SNAPSHOT_VERSION,
			key: "/market/products?after=t2",
			products,
			nextPageToken: "t3",
			originToken: "",
			scrollY: 0,
		});
		render(list(), { wrapper: IntlTestWrapper });
		expect(lastOptions()?.restoredSnapshot?.nextPageToken).toBe("t3");
		expect(lastOptions()?.originToken).toBe("");
	});

	it("drops the URL token when the filters change", () => {
		window.history.replaceState(null, "", "/market/products?after=t2");
		const view = render(list(), { wrapper: IntlTestWrapper });
		expect(lastOptions()?.originToken).toBe("t2");
		window.history.replaceState(
			null,
			"",
			"/market/products?tab=follow&after=t2",
		);
		view.rerender(
			React.createElement(MarketProductsList, {
				products,
				fetchParams: { keyword: "", sort: 2 },
				sortLinks,
				currentSort: "推薦",
				pageSize: 24,
				initialDone: false,
			}),
		);
		expect(lastOptions()?.originToken).toBe("");
		expect(new URLSearchParams(window.location.search).get("after")).toBeNull();
	});

	it("keeps the preview from writing load-more tokens into the page URL", () => {
		render(
			React.createElement(MarketProductsList, {
				products,
				fetchParams,
				sortLinks,
				currentSort: "推薦",
				pageSize: 24,
				initialDone: false,
				previewMode: true,
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(lastOptions()?.syncUrl).toBe(false);
	});
});

describe("follow tab by sign-in state", () => {
	function renderFollow() {
		products = [];
		return render(
			React.createElement(MarketProductsList, {
				products,
				fetchParams: { keyword: "", followedStores: true },
				sortLinks,
				currentSort: "推薦",
				isFollowMode: true,
				pageSize: 24,
				initialDone: false,
			}),
			{ wrapper: IntlTestWrapper },
		);
	}

	it("asks a guest to log in instead of claiming there are no followed stores", () => {
		listState.followGate = "guest";
		renderFollow();
		expect(screen.getByText("登入後查看追蹤店家的新品")).toBeTruthy();
		expect(screen.queryByText("追蹤的商家目前沒有上架的商品")).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "登入 / 註冊" }));
		expect(loginOverlay.open).toHaveBeenCalled();
	});

	it("asks a seller to switch to the buyer account", () => {
		listState.followGate = "switchRole";
		renderFollow();
		expect(screen.getByText("切換到買家帳號後查看")).toBeTruthy();
	});

	it("shows a retry state, not the empty state, when the timeline fails", () => {
		listState.failed = true;
		renderFollow();
		expect(screen.queryByText("追蹤的商家目前沒有上架的商品")).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "重試" }));
		expect(listState.retry).toHaveBeenCalled();
	});

	it("shows the empty state only for a signed-in buyer with nothing to show", () => {
		renderFollow();
		expect(screen.getByText("追蹤的商家目前沒有上架的商品")).toBeTruthy();
	});
});
