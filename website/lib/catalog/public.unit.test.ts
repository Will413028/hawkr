import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	HashtagMatch,
	ProductSort,
	ProductSummarySchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	StoreCardSchema,
	StoreCardStatus,
} from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { twd } from "@/tests/helpers/money";

const client = vi.hoisted(() => ({
	listCollectionProducts: vi.fn(),
	searchProducts: vi.fn(),
	getProductFilterOptions: vi.fn(),
	getProduct: vi.fn(),
	suggestProductNames: vi.fn(),
	suggestHashtags: vi.fn(),
	suggestTrendingHashtags: vi.fn(),
	listCategories: vi.fn(),
}));
const transport = vi.hoisted(() => vi.fn());
vi.mock("@/lib/connect/catalog", () => ({
	catalogPublicClient: (opts: unknown) => {
		transport(opts);
		return client;
	},
}));

const {
	getProduct,
	getProductFilterOptions,
	listCollectionProducts,
	searchProducts,
	suggestHashtags,
	toProductCard,
	trendingHashtags,
} = await import("./public");

beforeEach(() => {
	vi.resetAllMocks();
});

describe("catalog public reads", () => {
	it("sends the filter as the contract shape and keeps the signal out of the transport", async () => {
		client.searchProducts.mockResolvedValue({
			products: [],
			nextPageToken: "",
		});
		const signal = new AbortController().signal;
		await searchProducts(
			{
				filter: {
					categoryIds: ["c1"],
					priceMin: 100,
					priceMax: 0,
					hashtags: ["芒果"],
					matchAllHashtags: true,
					storeIds: ["s1"],
				},
				sort: ProductSort.SALES,
				pageSize: 24,
				pageToken: "tok",
			},
			{ locale: "en", visitorIp: "203.0.113.8", signal },
		);
		expect(transport).toHaveBeenCalledWith({
			locale: "en",
			visitorIp: "203.0.113.8",
		});
		expect(client.searchProducts).toHaveBeenCalledWith(
			{
				query: "",
				filter: {
					categoryIds: ["c1"],
					priceMin: BigInt(100),
					priceMax: BigInt(0),
					hashtags: ["芒果"],
					hashtagMatch: HashtagMatch.ALL,
					storeIds: ["s1"],
				},
				sort: ProductSort.SALES,
				pageSize: 24,
				pageToken: "tok",
			},
			{ signal },
		);
	});

	it("returns the currency the server used for the price filter", async () => {
		client.searchProducts.mockResolvedValue({
			products: [],
			nextPageToken: "",
			totalSize: 0,
			totalSizeIsLowerBound: false,
			priceFilterCurrencyCode: "USD",
		});
		expect((await searchProducts({})).priceFilterCurrencyCode).toBe("USD");
	});

	it("leaves unset prices out and matches any hashtag by default", async () => {
		client.searchProducts.mockResolvedValue({
			products: [],
			nextPageToken: "",
		});
		await searchProducts({});
		const [req] = client.searchProducts.mock.calls[0];
		expect(req.query).toBe("");
		expect(req.filter).not.toHaveProperty("priceMin");
		expect(req.filter).not.toHaveProperty("priceMax");
		expect(req.filter.hashtagMatch).toBe(HashtagMatch.ANY);
		expect(req.sort).toBe(ProductSort.UNSPECIFIED);
		expect(req.pageToken).toBe("");
	});

	it("reads a collection page by its id and token", async () => {
		client.listCollectionProducts.mockResolvedValue({
			products: [
				create(ProductSummarySchema, {
					id: "p1",
					minPrice: twd(1),
					maxPrice: twd(1),
				}),
			],
			nextPageToken: "next",
		});
		const signal = new AbortController().signal;
		const page = await listCollectionProducts(
			{ collectionId: "col-1", pageSize: 20, pageToken: "prev" },
			{ locale: "en", signal },
		);
		expect(transport).toHaveBeenCalledWith({ locale: "en" });
		expect(client.listCollectionProducts).toHaveBeenCalledWith(
			{ collectionId: "col-1", pageSize: 20, pageToken: "prev" },
			{ signal },
		);
		expect(client.searchProducts).not.toHaveBeenCalled();
		expect(page.nextPageToken).toBe("next");
		expect(page.items.map((p) => p.id)).toEqual(["p1"]);
	});

	it("returns the search page with its token and the total's lower-bound flag", async () => {
		client.searchProducts.mockResolvedValue({
			products: [
				create(ProductSummarySchema, {
					id: "p1",
					title: "芒果",
					minPrice: twd(1),
					maxPrice: twd(1),
				}),
			],
			nextPageToken: "next",
			totalSize: 1000,
			totalSizeIsLowerBound: true,
		});
		const page = await searchProducts({ query: "芒果", pageToken: "prev" });
		expect(client.searchProducts.mock.calls[0][0]).toMatchObject({
			query: "芒果",
			pageToken: "prev",
		});
		expect(page).toMatchObject({
			nextPageToken: "next",
			total: 1000,
			totalIsLowerBound: true,
		});
		expect(page.items.map((p) => p.id)).toEqual(["p1"]);
	});

	it("maps NOT_FOUND to null and rethrows other errors", async () => {
		client.getProduct.mockRejectedValueOnce(
			new ConnectError("gone", Code.NotFound),
		);
		await expect(getProduct("p1")).resolves.toBeNull();
		const outage = new ConnectError("down", Code.Unavailable);
		client.getProduct.mockRejectedValueOnce(outage);
		await expect(getProduct("p1")).rejects.toBe(outage);
	});

	it("searches hashtags by substring and converts counts to numbers", async () => {
		client.suggestHashtags.mockResolvedValue({
			hashtags: [{ name: "芒果", display: "芒果", productCount: BigInt(12) }],
		});
		client.suggestTrendingHashtags.mockResolvedValue({
			hashtags: [{ name: "鳳梨", display: "鳳梨", productCount: BigInt(3) }],
		});
		await expect(
			suggestHashtags("芒", { contains: true, maxResults: 10 }),
		).resolves.toEqual([{ name: "芒果", display: "芒果", productCount: 12 }]);
		expect(client.suggestHashtags.mock.calls[0][0]).toEqual({
			query: "芒",
			contains: true,
			maxResults: 10,
		});
		await expect(trendingHashtags(5)).resolves.toEqual([
			{ name: "鳳梨", display: "鳳梨", productCount: 3 },
		]);
		expect(client.suggestTrendingHashtags.mock.calls[0][0]).toEqual({
			maxResults: 5,
		});
	});

	it("shows the store on a card only while it is open", () => {
		const store = (status: StoreCardStatus) =>
			create(StoreCardSchema, {
				id: "s1",
				storeCode: "abc",
				name: " 小農 ",
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000010",
				status,
			});
		const open = toProductCard(
			create(ProductSummarySchema, {
				id: "p1",
				minPrice: twd(1),
				maxPrice: twd(1),
				store: store(StoreCardStatus.OPEN),
			}),
		);
		expect(open.store).toMatchObject({ id: "s1", name: "小農" });
		for (const status of [
			StoreCardStatus.UNSPECIFIED,
			...Object.values(StoreCardStatus).filter(
				(v): v is StoreCardStatus =>
					typeof v === "number" && v !== StoreCardStatus.OPEN,
			),
		]) {
			const card = toProductCard(
				create(ProductSummarySchema, {
					id: "p1",
					minPrice: twd(1),
					maxPrice: twd(1),
					store: store(status),
				}),
			);
			expect(card.store).toBeUndefined();
		}
	});
});

describe("catalog filter options", () => {
	it("sends the same filter shape and maps counts, prices and total", async () => {
		client.getProductFilterOptions.mockResolvedValue({
			categories: [{ categoryId: "c1", productCount: 4 }],
			onSaleProductCount: 2,
			minPrice: twd(50),
			maxPrice: twd(90),
			totalSize: 1000,
			totalSizeIsLowerBound: true,
		});
		const result = await getProductFilterOptions({
			query: "茶",
			filter: { onSale: true },
		});
		expect(client.getProductFilterOptions.mock.calls[0]?.[0]).toMatchObject({
			query: "茶",
			filter: { onSale: true, hashtagMatch: HashtagMatch.ANY },
		});
		expect(result).toEqual({
			categoryCounts: { c1: 4 },
			onSaleCount: 2,
			minPrice: twd(50),
			maxPrice: twd(90),
			total: { size: 1000, isLowerBound: true },
		});
	});

	it("leaves unset prices out", async () => {
		client.getProductFilterOptions.mockResolvedValue({
			categories: [],
			onSaleProductCount: 0,
			totalSize: 0,
			totalSizeIsLowerBound: false,
		});
		const result = await getProductFilterOptions({});
		expect(result).not.toHaveProperty("minPrice");
		expect(result).not.toHaveProperty("maxPrice");
	});
});
