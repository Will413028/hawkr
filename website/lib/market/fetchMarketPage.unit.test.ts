import { beforeEach, describe, expect, it, vi } from "vitest";
import { ProductSort, searchProducts } from "@/lib/catalog/public";
import { buyerAppClient } from "@/lib/connect/buyer";
import { fetchMarketTokenPage } from "./fetchMarketPage";

vi.mock("@/lib/catalog/public", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/lib/catalog/public")>()),
	searchProducts: vi.fn(),
}));
vi.mock("@/lib/connect/buyer", () => ({ buyerAppClient: vi.fn() }));

const listFollowedStoreProducts = vi.fn();

beforeEach(() => {
	vi.resetAllMocks();
	vi.mocked(buyerAppClient).mockReturnValue({
		listFollowedStoreProducts,
	} as unknown as ReturnType<typeof buyerAppClient>);
	listFollowedStoreProducts.mockResolvedValue({
		products: [],
		nextPageToken: "f2",
	});
	vi.mocked(searchProducts).mockResolvedValue({
		items: [],
		nextPageToken: "s2",
		total: 0,
		totalIsLowerBound: false,
	});
});

describe("fetchMarketTokenPage", () => {
	it("reads the followed-stores timeline without public filters", async () => {
		const page = await fetchMarketTokenPage({
			fetchParams: { keyword: "", followedStores: true },
			pageSize: 24,
			pageToken: "f1",
		});
		expect(listFollowedStoreProducts).toHaveBeenCalledWith(
			{ pageSize: 24, pageToken: "f1" },
			{ signal: undefined },
		);
		expect(searchProducts).not.toHaveBeenCalled();
		expect(page.nextPageToken).toBe("f2");
	});

	it("searches when a keyword is present", async () => {
		await fetchMarketTokenPage({
			fetchParams: {
				keyword: " 蘋果 ",
				categoryIds: ["c1"],
				hashtags: ["當季"],
			},
			pageSize: 24,
			transport: { locale: "en" },
		});
		expect(searchProducts).toHaveBeenCalledWith(
			{
				query: "蘋果",
				filter: { categoryIds: ["c1"], hashtags: ["當季"] },
				pageSize: 24,
				pageToken: "",
			},
			{ locale: "en", signal: undefined },
		);
	});

	it("browses by category ids, price and sort without a keyword", async () => {
		const page = await fetchMarketTokenPage({
			fetchParams: {
				keyword: "  ",
				categoryIds: ["c1", "c2"],
				priceMin: 100,
				priceMax: 500,
				sort: ProductSort.PRICE_ASC,
			},
			pageSize: 24,
			pageToken: "l1",
		});
		expect(searchProducts).toHaveBeenCalledWith(
			{
				query: "",
				filter: { categoryIds: ["c1", "c2"], priceMin: 100, priceMax: 500 },
				sort: ProductSort.PRICE_ASC,
				pageSize: 24,
				pageToken: "l1",
			},
			{ signal: undefined },
		);
		expect(page.nextPageToken).toBe("s2");
	});

	it("asks for on sale products and carries the response total", async () => {
		vi.mocked(searchProducts).mockResolvedValueOnce({
			items: [],
			nextPageToken: "",
			total: 1000,
			totalIsLowerBound: true,
		});
		const page = await fetchMarketTokenPage({
			fetchParams: { keyword: "", onSale: true },
			pageSize: 24,
		});
		expect(vi.mocked(searchProducts).mock.calls.at(-1)?.[0].filter).toEqual({
			onSale: true,
		});
		expect(page.total).toEqual({ size: 1000, isLowerBound: true });
	});
});
