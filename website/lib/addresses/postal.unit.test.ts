import { describe, expect, it } from "vitest";
import { addressLineOf, postalAddressOf } from "./postal";

describe("postalAddressOf", () => {
	it("sends TW with the area codes and one trimmed address line", () => {
		expect(
			postalAddressOf({
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000050",
				addressLine: " 一號 ",
			}),
		).toEqual({
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000050",
			addressLines: ["一號"],
		});
	});

	it("sends no address line for a blank line", () => {
		expect(
			postalAddressOf({
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000050",
				addressLine: "  ",
			}).addressLines,
		).toEqual([]);
	});
});

describe("addressLineOf", () => {
	it("joins lines with a space and treats a missing address as empty", () => {
		expect(addressLineOf({ addressLines: ["一號", "二樓"] })).toBe("一號 二樓");
		expect(addressLineOf(undefined)).toBe("");
	});
});
