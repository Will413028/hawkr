import { describe, expect, it } from "vitest";
import { productSchema } from "./jsonld";

describe("productSchema currency", () => {
	it("puts the given currency on a single offer", () => {
		const schema = productSchema({
			name: "x",
			url: "https://example.com/products/9",
			price: 5,
			priceCurrency: "USD",
		});
		expect(schema.offers).toMatchObject({
			"@type": "Offer",
			price: 5,
			priceCurrency: "USD",
		});
	});

	it("puts the given currency on an aggregate offer", () => {
		const schema = productSchema({
			name: "x",
			url: "https://example.com/products/9",
			priceRange: { low: 5, high: 9 },
			priceCurrency: "USD",
		});
		expect(schema.offers).toMatchObject({
			"@type": "AggregateOffer",
			priceCurrency: "USD",
		});
	});

	it("leaves the offer out instead of guessing when no currency is known", () => {
		const schema = productSchema({
			name: "x",
			url: "https://example.com/products/9",
			price: 5,
		});
		expect(schema.offers).toBeUndefined();
	});
});
