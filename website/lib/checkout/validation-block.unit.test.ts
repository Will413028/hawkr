import { describe, expect, it } from "vitest";
import { checkoutValidationBlock } from "./validation-block";

describe("checkoutValidationBlock", () => {
	it("does not block before validation has produced a result", () => {
		expect(
			checkoutValidationBlock({
				valid: null,
				deliveryTemp: null,
				validationErrors: [],
				fallback: "fallback",
			}),
		).toBeNull();
	});

	it("does not block a valid result with a usable delivery temperature", () => {
		expect(
			checkoutValidationBlock({
				valid: true,
				deliveryTemp: "3202",
				validationErrors: [],
				fallback: "fallback",
			}),
		).toBeNull();
	});

	it("blocks with the server message when valid is false", () => {
		expect(
			checkoutValidationBlock({
				valid: false,
				deliveryTemp: "3202",
				validationErrors: [{ errorMessage: "server says no" }],
				fallback: "fallback",
			}),
		).toBe("server says no");
	});

	it("blocks with the server message when no delivery temperature is usable", () => {
		expect(
			checkoutValidationBlock({
				valid: true,
				deliveryTemp: null,
				validationErrors: [{ errorMessage: "mixed temperatures" }],
				fallback: "fallback",
			}),
		).toBe("mixed temperatures");
	});

	it("falls back to the existing validation failure label without server text", () => {
		expect(
			checkoutValidationBlock({
				valid: true,
				deliveryTemp: null,
				validationErrors: [],
				fallback: "fallback",
			}),
		).toBe("fallback");
	});
});
