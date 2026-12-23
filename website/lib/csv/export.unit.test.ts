import { describe, expect, it } from "vitest";
import { buildCsvContent } from "./export";

describe("buildCsvContent", () => {
	it("joins rows with commas and newlines", () => {
		expect(
			buildCsvContent([
				["a", "b"],
				["1", "2"],
			]),
		).toBe('"a","b"\n"1","2"');
	});

	it("escapes embedded double quotes by doubling them", () => {
		expect(buildCsvContent([['he said "hi"']])).toBe('"he said ""hi"""');
	});

	it("keeps buyer text from running as a formula", () => {
		expect(
			buildCsvContent([["=1+1", "+886912", "-A1", "@x", "-12.5", "1660"]]),
		).toBe(`"'=1+1","'+886912","'-A1","'@x","-12.5","1660"`);
	});

	it("returns an empty string for no rows", () => {
		expect(buildCsvContent([])).toBe("");
	});
});
