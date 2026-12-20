import { MoneyError } from "@hawkr/api/proto/money";
import { describe, expect, it } from "vitest";
import { storeCurrencyOf } from "./store-currency";

describe("storeCurrencyOf", () => {
	it("is the currency the store reports", () => {
		expect(storeCurrencyOf({ store: { currencyCode: "USD" } })).toBe("USD");
	});

	it("refuses a store without a currency instead of defaulting", () => {
		expect(() => storeCurrencyOf({})).toThrow(MoneyError);
		expect(() => storeCurrencyOf({ store: { currencyCode: "" } })).toThrow(
			MoneyError,
		);
	});
});
