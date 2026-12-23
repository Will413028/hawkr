import { beforeEach, describe, expect, it, vi } from "vitest";
import { ProductSort } from "@/lib/catalog/public";
import { deriveMarketListView } from "@/lib/market/deriveListView";

const catalogSortMessage = vi.hoisted(() =>
	vi.fn((sort: number) => `sort-${sort}`),
);
const formatUiMessage = vi.hoisted(() =>
	vi.fn((message: string) => `shared-${message}`),
);

vi.mock("@hawkr/ui-text/keys", () => ({
	catalogProductSort: catalogSortMessage,
}));

vi.mock("@/lib/i18n/ui-text", () => ({
	uiTextFor: () => formatUiMessage,
	optionalText: (
		format: (message: string) => string,
		message: string | undefined,
	) => (message ? format(message) : undefined),
}));

describe("deriveMarketListView", () => {
	beforeEach(() => {
		catalogSortMessage.mockClear();
		formatUiMessage.mockClear();
	});

	it("gets every sort label from the shared ProductSort catalog", () => {
		const result = deriveMarketListView(
			{},
			{ categoryList: [], trendingHashtags: [] },
		);

		expect(result.sortLinks.map((item) => item.label)).toEqual(
			[
				ProductSort.RELEVANCE,
				ProductSort.LATEST,
				ProductSort.SALES,
				ProductSort.PRICE_ASC,
				ProductSort.PRICE_DESC,
				ProductSort.RATING,
			].map((sort) => `shared-sort-${sort}`),
		);
		expect(catalogSortMessage.mock.calls).toEqual(
			expect.arrayContaining(
				[
					ProductSort.RELEVANCE,
					ProductSort.LATEST,
					ProductSort.SALES,
					ProductSort.PRICE_ASC,
					ProductSort.PRICE_DESC,
					ProductSort.RATING,
				].map((sort) => [sort]),
			),
		);
	});
});

describe("deriveMarketListView on sale", () => {
	const data = {
		categoryList: [{ id: "c1", name: "蔬菜", children: [] }],
		trendingHashtags: [{ name: "有機" }],
	};

	it("keeps onSale on sort, hashtag and chip links and drops it on clear all", () => {
		const view = deriveMarketListView(
			{ onSale: "1", categories: "c1", priceMin: "1" },
			data,
		);
		expect(view.currentOnSale).toBe(true);
		expect(view.hasActiveFilters).toBe(true);
		expect(view.fetchParams.onSale).toBe(true);
		for (const link of [...view.sortLinks, ...view.hashtagLinks]) {
			expect(link.href).toContain("onSale=1");
		}
		for (const chip of view.appliedChips) {
			expect(chip.href.includes("onSale=1")).toBe(chip.kind !== "onSale");
		}
		expect(view.clearAllHref).not.toContain("onSale");
	});

	it("counts on sale alone as an active filter only for the value 1", () => {
		expect(deriveMarketListView({ onSale: "1" }, data).hasActiveFilters).toBe(
			true,
		);
		const off = deriveMarketListView({ onSale: "0" }, data);
		expect(off.hasActiveFilters).toBe(false);
		expect(off.fetchParams).not.toHaveProperty("onSale");
	});
});
