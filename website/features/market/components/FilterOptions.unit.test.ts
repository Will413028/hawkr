/** @vitest-environment jsdom */

import { create } from "@bufbuild/protobuf";
import { MoneySchema } from "@hawkr/api/gen/google/type/money_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import MarketProductsListLayout from "@/features/market/products/MarketProductsListLayout";
import {
	getProductFilterOptions,
	type ProductFilterOptions,
} from "@/lib/catalog/public";
import { deriveMarketListView } from "@/lib/market/deriveListView";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

vi.mock("@/lib/catalog/public", async (original) => ({
	...(await original<typeof import("@/lib/catalog/public")>()),
	getProductFilterOptions: vi.fn(),
}));
vi.mock("@/features/market/components/MarketClientShell", () => ({
	default: ({ sidebar }: { sidebar: React.ReactNode }) => sidebar,
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({
		scroll: _scroll,
		...props
	}: React.AnchorHTMLAttributes<HTMLAnchorElement> & { scroll?: boolean }) =>
		React.createElement("a", props),
}));
const push = vi.hoisted(() => vi.fn());
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push, replace: vi.fn(), refresh: vi.fn() }),
}));
vi.mock("@/lib/intl/use-router", () => ({
	useLocalizedHref: (href: string) => href,
}));
const updateUrlParams = vi.hoisted(() => vi.fn());
vi.mock("@/lib/navigation/url-params", () => ({ updateUrlParams }));

const categories = [
	{
		id: "1",
		name: "蔬菜",
		children: [
			{ id: "11", name: "葉菜", children: [] },
			{ id: "12", name: "根莖", children: [] },
			{ id: "13", name: "菇類", children: [] },
		],
	},
	{
		id: "2",
		name: "水果",
		children: [{ id: "21", name: "柑橘", children: [] }],
	},
];

function options(
	overrides: Partial<ProductFilterOptions> = {},
): ProductFilterOptions {
	return {
		categoryCounts: { "11": 3, "12": 4 },
		onSaleCount: 2,
		minPrice: create(MoneySchema, { currencyCode: "TWD", units: BigInt(50) }),
		maxPrice: create(MoneySchema, {
			currencyCode: "TWD",
			units: BigInt(3200),
		}),
		total: { size: 7, isLowerBound: false },
		...overrides,
	};
}

let client: QueryClient;

function layout(params: Record<string, string> = {}) {
	const view = deriveMarketListView(params, {
		categoryList: categories,
		trendingHashtags: [],
	});
	return React.createElement(
		IntlTestWrapper,
		null,
		React.createElement(
			QueryClientProvider,
			{ client },
			React.createElement(MarketProductsListLayout, {
				categories,
				sellerStories: [],
				productGrid: null,
				pageSize: 24,
				...view,
			}),
		),
	);
}

function openCategories() {
	fireEvent.click(screen.getByRole("button", { name: /^分類/ }));
	return screen.getByRole("dialog", { name: "分類篩選" });
}

const onSaleBox = () =>
	screen.getByRole("checkbox", { name: /只看特價/ }) as HTMLInputElement;

beforeEach(() => {
	vi.clearAllMocks();
	client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	vi.mocked(getProductFilterOptions).mockResolvedValue(options());
	vi.stubGlobal("matchMedia", () => ({
		matches: false,
		addEventListener: vi.fn(),
		removeEventListener: vi.fn(),
	}));
});

afterEach(() => {
	cleanup();
	client.clear();
	vi.unstubAllGlobals();
});

describe("market filter options", () => {
	it("groups thousands in the visible counts", async () => {
		vi.mocked(getProductFilterOptions).mockResolvedValue(
			options({ onSaleCount: 1243 }),
		);
		render(layout());
		await waitFor(() =>
			expect(
				onSaleBox().closest("label")?.querySelector(".tabular-nums")
					?.textContent,
			).toBe("1,243"),
		);
	});

	it("shows subcategory counts, top level sums, and disables empty leaves", async () => {
		render(layout());
		await screen.findByText(/目前商品/);
		const dialog = openCategories();
		const top = within(dialog).getByRole("button", { name: /蔬菜/ });
		expect(top.textContent).toContain("7 件商品");
		const emptyTop = within(dialog).getByRole("button", { name: /水果/ });
		expect((emptyTop as HTMLButtonElement).disabled).toBe(false);
		const leaf = within(dialog).getByRole("checkbox", {
			name: /葉菜.*3 件商品/,
		}) as HTMLInputElement;
		expect(leaf.disabled).toBe(false);
		const empty = within(dialog).getByRole("checkbox", {
			name: /菇類.*0 件商品/,
		}) as HTMLInputElement;
		expect(empty.disabled).toBe(true);
		fireEvent.click(emptyTop);
		expect(
			(
				within(dialog).getByRole("checkbox", {
					name: /柑橘/,
				}) as HTMLInputElement
			).disabled,
		).toBe(true);
	});

	it("keeps a checked empty category removable", async () => {
		render(layout({ categories: "13" }));
		await screen.findByText(/目前商品/);
		const dialog = openCategories();
		const box = within(dialog).getByRole("checkbox", {
			name: /菇類/,
		}) as HTMLInputElement;
		expect(box.disabled).toBe(false);
		fireEvent.click(box);
		expect(updateUrlParams).toHaveBeenCalledWith({
			category: null,
			categories: null,
		});
	});

	it("shows the price range and the total on the close button", async () => {
		render(layout());
		expect((await screen.findByText(/目前商品/)).textContent).toBe(
			"目前商品 NT$ 50–NT$ 3,200",
		);
		const dialog = openCategories();
		expect(
			within(dialog).getByRole("button", { name: "顯示 7 件商品" }),
		).toBeTruthy();
		expect(within(dialog).queryByRole("button", { name: "完成" })).toBeNull();
	});

	it("says more than the returned cap when the total is a lower bound", async () => {
		vi.mocked(getProductFilterOptions).mockResolvedValue(
			options({ total: { size: 1000, isLowerBound: true } }),
		);
		render(layout());
		await screen.findByText(/目前商品/);
		expect(
			within(openCategories()).getByRole("button", {
				name: "顯示超過 1,000 件商品",
			}),
		).toBeTruthy();
	});

	it("hides the price range when the response has no prices", async () => {
		vi.mocked(getProductFilterOptions).mockResolvedValue(
			options({ minPrice: undefined, maxPrice: undefined }),
		);
		render(layout());
		await waitFor(() =>
			expect(onSaleBox().closest("label")?.textContent).toContain("2"),
		);
		expect(screen.queryByText(/目前商品/)).toBeNull();
	});

	it("toggles on sale in the url and disables it at zero unless checked", async () => {
		vi.mocked(getProductFilterOptions).mockResolvedValue(
			options({ onSaleCount: 0 }),
		);
		const view = render(layout());
		await screen.findByText(/目前商品/);
		expect(onSaleBox().disabled).toBe(true);
		view.rerender(layout({ onSale: "1" }));
		await waitFor(() => expect(onSaleBox().checked).toBe(true));
		expect(onSaleBox().disabled).toBe(false);
		fireEvent.click(onSaleBox());
		expect(updateUrlParams).toHaveBeenCalledWith({ onSale: null });
	});

	it("checks on sale into the url", () => {
		render(layout());
		fireEvent.click(onSaleBox());
		expect(updateUrlParams).toHaveBeenCalledWith({ onSale: "1" });
	});

	it("shows a removable applied chip and keeps on sale when applying a price", () => {
		render(layout({ onSale: "1" }));
		expect(
			screen.getByRole("link", { name: "移除只看特價" }).getAttribute("href"),
		).toBe("/market/products");
		fireEvent.change(screen.getByLabelText("最低價"), {
			target: { value: "10" },
		});
		const form = screen.getByLabelText("最低價").closest("form");
		expect(
			form?.querySelector<HTMLInputElement>('input[name="onSale"]')?.value,
		).toBe("1");
		fireEvent.submit(form as HTMLFormElement);
		expect(push).toHaveBeenCalledWith("/market/products?onSale=1&priceMin=10", {
			scroll: false,
		});
	});

	it("shows nothing extra while loading or after a failure", async () => {
		let fail!: (error: Error) => void;
		vi.mocked(getProductFilterOptions).mockReturnValue(
			new Promise<ProductFilterOptions>((_, reject) => {
				fail = reject;
			}),
		);
		render(layout());
		const dialog = openCategories();
		const expectPlain = () => {
			expect(screen.queryByText(/件商品/)).toBeNull();
			expect(screen.queryByText(/目前商品/)).toBeNull();
			expect(onSaleBox().disabled).toBe(false);
			expect(
				(
					within(dialog).getByRole("checkbox", {
						name: "菇類",
					}) as HTMLInputElement
				).disabled,
			).toBe(false);
			expect(within(dialog).getByRole("button", { name: "完成" })).toBeTruthy();
		};
		expectPlain();
		await act(async () => fail(new Error("unavailable")));
		await waitFor(() =>
			expect(client.getQueryCache().findAll()[0]?.state.status).toBe("error"),
		);
		expectPlain();
	});

	it("drops the previous counts when the next condition fails", async () => {
		const view = render(layout());
		await screen.findByText(/目前商品/);
		vi.mocked(getProductFilterOptions).mockRejectedValue(new Error("down"));
		view.rerender(layout({ onSale: "1" }));
		await waitFor(() => expect(screen.queryByText(/目前商品/)).toBeNull());
		expect(onSaleBox().closest("label")?.textContent).toBe("只看特價");
	});

	it("refetches for a changed condition, keeps the old counts meanwhile and ignores the stale answer", async () => {
		const answers: Array<(value: ProductFilterOptions) => void> = [];
		const signals: AbortSignal[] = [];
		vi.mocked(getProductFilterOptions).mockImplementation(
			(_params, opts) =>
				new Promise<ProductFilterOptions>((resolve) => {
					answers.push(resolve);
					if (opts?.signal) signals.push(opts.signal);
				}),
		);
		const view = render(layout());
		await act(async () => answers[0]?.(options({ onSaleCount: 2 })));
		view.rerender(layout({ q: "a" }));
		expect(onSaleBox().closest("label")?.textContent).toContain("2");
		view.rerender(layout({ q: "ab" }));
		await act(async () => answers[2]?.(options({ onSaleCount: 9 })));
		await act(async () => {
			answers[1]?.(options({ onSaleCount: 5 }));
			await new Promise((resolve) => setTimeout(resolve, 50));
		});
		expect(onSaleBox().closest("label")?.textContent).toContain("9");
		expect(onSaleBox().closest("label")?.textContent).not.toContain("5");
		expect(signals).toHaveLength(3);
		expect(signals[1]?.aborted).toBe(true);
	});

	it("sends every condition, does not refetch for a sort change, and skips the follow tab", async () => {
		const view = render(
			layout({
				q: " 茶 ",
				categories: "11",
				priceMin: "1",
				priceMax: "9",
				hashtags: "有機",
				onSale: "1",
			}),
		);
		await screen.findByText(/目前商品/);
		expect(vi.mocked(getProductFilterOptions).mock.calls[0]?.[0]).toEqual({
			query: "茶",
			filter: {
				categoryIds: ["11"],
				priceMin: 1,
				priceMax: 9,
				hashtags: ["有機"],
				onSale: true,
			},
		});
		view.rerender(
			layout({
				q: " 茶 ",
				categories: "11",
				priceMin: "1",
				priceMax: "9",
				hashtags: "有機",
				onSale: "1",
				sort: "銷量最高",
			}),
		);
		expect(getProductFilterOptions).toHaveBeenCalledTimes(1);
		view.rerender(layout({ tab: "follow" }));
		expect(getProductFilterOptions).toHaveBeenCalledTimes(1);
		expect(screen.queryByText(/目前商品/)).toBeNull();
	});
});
