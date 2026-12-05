import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const source = readFileSync(
	new URL("./SkuShippingEditor.tsx", import.meta.url),
	"utf8",
);

describe("SkuShippingEditor carriers", () => {
	it("offers only the TAQBIN carrier", () => {
		expect(source).toMatch(
			/const CARRIERS: string\[\] = \[ShippingMethod\.TAQBIN\];/,
		);
		expect(source).not.toContain("SEVEN_ELEVEN_STORE_PICKUP");
	});

	it("still renders a card for a selected method outside CARRIERS", () => {
		expect(source).toMatch(
			/\.\.\.selected\.map\(\(m\) => m\.type\)\.filter\(\(t\) => !CARRIERS\.includes\(t\)\)/,
		);
	});
});
