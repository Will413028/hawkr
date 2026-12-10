import { beforeEach, describe, expect, it, vi } from "vitest";
import { GET as getProducts } from "./products/route";
import { GET as getSuggestions } from "./suggest/route";

const mocks = vi.hoisted(() => ({
	search: vi.fn(),
	list: vi.fn(),
	suggest: vi.fn(),
}));
vi.mock("@/lib/catalog/public", () => ({
	searchProducts: mocks.search,
	listProducts: mocks.list,
	suggestProductNames: mocks.suggest,
}));

function card(id: string, categoryId = "fruit") {
	return { id, categoryId, title: id, minPrice: 1, maxPrice: 1 };
}

function request(path: string, query = "q=芒果&page_size=6&locale=en") {
	return new Request(`https://hawkr.test/api/public/search/${path}?${query}`, {
		headers: { "x-real-ip": "203.0.113.8" },
	});
}

beforeEach(() => {
	vi.resetAllMocks();
	mocks.list.mockResolvedValue({ items: [], nextPageToken: "" });
});

describe("public search BFF", () => {
	it.each([
		["products", getProducts, mocks.search],
		["suggest", getSuggestions, mocks.suggest],
	] as const)(
		"returns a retryable non-cacheable error for %s instead of a successful empty result",
		async (path, get, upstream) => {
			upstream.mockRejectedValue(new Error("private upstream diagnostic"));
			const response = await get(request(path));
			expect(response.status).toBe(502);
			expect(response.headers.get("cache-control")).toBe("no-store");
			const body = await response.json();
			expect(body).not.toHaveProperty("items");
			expect(body).not.toHaveProperty("suggestions");
			expect(JSON.stringify(body)).not.toContain("private upstream diagnostic");
			expect(mocks.list).not.toHaveBeenCalled();
		},
	);

	it("forwards the keyword, page size, locale, visitor IP and cancellation to SearchProducts", async () => {
		mocks.search.mockResolvedValue({
			items: [],
			nextPageToken: "",
			total: 0,
			totalIsLowerBound: false,
		});
		const req = request("products", "q=%20芒果%20&page_size=40&locale=en");
		await getProducts(req);
		expect(mocks.search).toHaveBeenCalledWith(
			{ query: "芒果", pageSize: 12 },
			expect.objectContaining({
				locale: "en",
				visitorIp: "203.0.113.8",
				signal: req.signal,
			}),
		);
	});

	it("caps the keyword at the contract's 100 runes instead of failing the search", async () => {
		mocks.search.mockResolvedValue({
			items: [],
			nextPageToken: "",
			total: 0,
			totalIsLowerBound: false,
		});
		mocks.suggest.mockResolvedValue([]);
		const long = "芒".repeat(120);
		const query = `q=${encodeURIComponent(long)}`;
		expect((await getProducts(request("products", query))).status).toBe(200);
		expect((await getSuggestions(request("suggest", query))).status).toBe(200);
		expect(mocks.search.mock.calls[0][0].query).toBe("芒".repeat(100));
		expect(mocks.suggest.mock.calls[0][0]).toBe("芒".repeat(100));
	});

	it("falls back to the default locale for an unsupported locale", async () => {
		mocks.suggest.mockResolvedValue([]);
		await getSuggestions(request("suggest", "q=芒果&locale=fr"));
		expect(mocks.suggest).toHaveBeenCalledWith(
			"芒果",
			10,
			expect.objectContaining({ locale: "zh-TW" }),
		);
	});

	it("fills with same-category products without duplicates and keeps the keyword total", async () => {
		mocks.search.mockResolvedValue({
			items: [card("mango")],
			nextPageToken: "next",
			total: 1000,
			totalIsLowerBound: true,
		});
		mocks.list.mockResolvedValue({
			items: [card("mango"), card("pineapple")],
			nextPageToken: "",
		});
		const response = await getProducts(request("products"));
		expect(response.status).toBe(200);
		const body = await response.json();
		expect(body.items.map((p: { id: string }) => p.id)).toEqual([
			"mango",
			"pineapple",
		]);
		expect(body.total).toBe(1000);
		expect(body.totalIsLowerBound).toBe(true);
		expect(mocks.list).toHaveBeenCalledWith(
			{ filter: { categoryIds: ["fruit"] }, pageSize: 8 },
			expect.objectContaining({ locale: "en" }),
		);
	});

	it("keeps authoritative keyword hits when the optional category fill fails", async () => {
		mocks.search.mockResolvedValue({
			items: [card("mango")],
			nextPageToken: "",
			total: 21,
			totalIsLowerBound: false,
		});
		mocks.list.mockRejectedValue(new Error("optional fill unavailable"));
		const response = await getProducts(request("products"));
		expect(response.status).toBe(200);
		expect(await response.json()).toEqual({
			items: [card("mango")],
			total: 21,
			totalIsLowerBound: false,
		});
	});

	it("does not start an optional category request after the visitor has canceled", async () => {
		const controller = new AbortController();
		const req = new Request(
			"https://hawkr.test/api/public/search/products?q=芒果",
			{ signal: controller.signal },
		);
		mocks.search.mockImplementation(async () => {
			controller.abort();
			return {
				items: [card("mango")],
				nextPageToken: "",
				total: 1,
				totalIsLowerBound: false,
			};
		});
		await getProducts(req);
		expect(mocks.list).not.toHaveBeenCalled();
	});

	it("returns trimmed, de-duplicated product name suggestions", async () => {
		mocks.suggest.mockResolvedValue([" 芒果乾 ", "芒果乾", "", "芒果冰"]);
		const response = await getSuggestions(request("suggest"));
		expect(response.status).toBe(200);
		expect(await response.json()).toEqual({
			suggestions: ["芒果乾", "芒果冰"],
		});
	});

	it.each([
		["products", getProducts],
		["suggest", getSuggestions],
	] as const)(
		"does not make an upstream %s request for an empty keyword",
		async (path, get) => {
			const response = await get(request(path, "q="));
			expect(response.status).toBe(200);
			expect(mocks.search).not.toHaveBeenCalled();
			expect(mocks.suggest).not.toHaveBeenCalled();
		},
	);
});
