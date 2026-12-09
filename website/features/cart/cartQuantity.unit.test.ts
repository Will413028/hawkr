import { describe, expect, it } from "vitest";
import {
	cartLineQuantityLimit,
	clampCartLineQuantity,
	MAX_CART_LINE_QUANTITY,
} from "./cartQuantity";

describe("cart line quantity limits", () => {
	it("caps a line at the module maximum even when stock is higher", () => {
		expect(MAX_CART_LINE_QUANTITY).toBe(99);
		expect(cartLineQuantityLimit(500)).toBe(99);
		expect(clampCartLineQuantity(150, 500)).toBe(99);
	});

	it("uses available stock when it is below the line maximum", () => {
		expect(cartLineQuantityLimit(4)).toBe(4);
		expect(clampCartLineQuantity(7, 4)).toBe(4);
		expect(clampCartLineQuantity(0, 4)).toBe(0);
	});
});
