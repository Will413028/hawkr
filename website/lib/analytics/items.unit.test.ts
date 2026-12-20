import type { CartLine } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { describe, expect, it } from "vitest";
import { cartLinesCurrency, moneyParams } from "./items";

const line = (currencyCode: string | undefined) =>
	({
		price: currencyCode
			? { currencyCode, units: BigInt(1), nanos: 0 }
			: undefined,
	}) as unknown as CartLine;

describe("cartLinesCurrency", () => {
	it("is the currency the line prices share", () => {
		expect(cartLinesCurrency([line("USD"), line("USD")])).toBe("USD");
	});

	it("is undefined when the lines disagree, have no price, or are empty", () => {
		expect(cartLinesCurrency([line("USD"), line("TWD")])).toBeUndefined();
		expect(cartLinesCurrency([line(undefined)])).toBeUndefined();
		expect(cartLinesCurrency([])).toBeUndefined();
	});
});

describe("moneyParams", () => {
	it("sends currency and value together or neither", () => {
		expect(moneyParams("USD", 12)).toEqual({ currency: "USD", value: 12 });
		expect(moneyParams(undefined, 12)).toEqual({});
	});
});
