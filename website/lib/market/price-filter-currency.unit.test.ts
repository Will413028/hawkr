import { afterEach, describe, expect, it, vi } from "vitest";
import {
	formatPriceFilterRange,
	publishPriceFilterCurrency,
	readPriceFilterCurrency,
	resetPriceFilterCurrency,
} from "@/lib/market/price-filter-currency";

vi.mock("@/lib/market/fetchMarketPage", () => ({
	fetchMarketTokenPage: vi.fn(async () => ({
		products: [],
		nextPageToken: "",
		priceFilterCurrencyCode: "USD",
	})),
}));

afterEach(() => resetPriceFilterCurrency());

describe("formatPriceFilterRange", () => {
	it("formats each bound in the currency the server reported", () => {
		expect(
			formatPriceFilterRange({ min: "100", max: "500", noMax: "OPEN" }, "TWD"),
		).toBe("NT$ 100 – NT$ 500");
		expect(
			formatPriceFilterRange({ min: "1250", max: "", noMax: "OPEN" }, "USD"),
		).toBe("US$ 12.50 – OPEN");
		expect(
			formatPriceFilterRange({ min: "", max: "500", noMax: "OPEN" }, "TWD"),
		).toBe("NT$ 0 – NT$ 500");
	});

	it("shows the bare numbers until the server has reported a currency", () => {
		expect(
			formatPriceFilterRange({ min: "100", max: "500", noMax: "OPEN" }, ""),
		).toBe("100 – 500");
	});

	it("keeps a non-numeric URL value as typed instead of throwing", () => {
		expect(
			formatPriceFilterRange({ min: "abc", max: "500", noMax: "OPEN" }, "TWD"),
		).toBe("abc – NT$ 500");
	});

	it("falls back to the raw value for a currency outside the platform table", () => {
		expect(
			formatPriceFilterRange({ min: "100", max: "500", noMax: "OPEN" }, "JPY"),
		).toBe("100 – 500");
	});
});

describe("the list response publishes the price filter currency", () => {
	it("publishes the code the page response carries", async () => {
		const { fetchMarketProductsPage } = await import(
			"@/lib/hooks/useMarketProducts"
		);
		expect(readPriceFilterCurrency()).toBe("");
		await fetchMarketProductsPage({
			fetchParams: { keyword: "" } as never,
			pageSize: 20,
			pageToken: "",
		});
		expect(readPriceFilterCurrency()).toBe("USD");
	});

	it("ignores an empty code so a followed-stores page does not erase it", () => {
		publishPriceFilterCurrency("TWD");
		publishPriceFilterCurrency("");
		expect(readPriceFilterCurrency()).toBe("TWD");
	});
});
