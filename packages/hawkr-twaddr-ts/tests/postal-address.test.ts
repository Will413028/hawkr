import { describe, expect, it } from "vitest";
import {
	areaNames,
	findAdministrativeArea,
	findLocality,
	formatArea,
	formatPostalAddress,
	hasRegionDataset,
} from "../src/postal-address";

const TW = {
	regionCode: "TW",
	administrativeArea: "63000",
	locality: "63000050",
	postalCode: "100",
	addressLines: ["重慶南路一段 122 號", "3 樓"],
};

const JP = {
	regionCode: "JP",
	administrativeArea: "東京都",
	locality: "千代田区",
	postalCode: "100-0001",
	addressLines: ["千代田 1-1"],
};

describe("postal-address", () => {
	it("has a dataset for TW only", () => {
		expect(hasRegionDataset("TW")).toBe(true);
		expect(hasRegionDataset("JP")).toBe(false);
	});

	it("formats a TW address from the dataset", () => {
		expect(formatPostalAddress(TW, "en")).toBe(
			"臺北市中正區重慶南路一段 122 號 3 樓",
		);
	});

	it("falls back to the lines for an unknown TW town", () => {
		expect(formatPostalAddress({ ...TW, locality: "x" }, "en")).toBe(
			"重慶南路一段 122 號 3 樓",
		);
	});

	it("formats another country in order with commas and the country name", () => {
		expect(formatPostalAddress(JP, "en")).toBe(
			"千代田 1-1, 千代田区, 東京都, 100-0001, Japan",
		);
		expect(formatPostalAddress(JP, "zh-TW")).toContain("日本");
	});

	it("falls back to the code for a malformed region", () => {
		expect(
			formatPostalAddress({ regionCode: "abc", addressLines: ["1-1"] }, "en"),
		).toBe("1-1, abc");
	});

	it("skips empty fields", () => {
		expect(
			formatPostalAddress({ regionCode: "JP", addressLines: ["1-1"] }, "en"),
		).toBe("1-1, Japan");
	});

	it("names the area from the dataset or as typed", () => {
		expect(areaNames(TW)).toEqual({
			administrativeArea: "臺北市",
			locality: "中正區",
		});
		expect(areaNames({ ...TW, locality: "" })).toEqual({
			administrativeArea: "臺北市",
			locality: "",
		});
		expect(areaNames(JP)).toEqual({
			administrativeArea: "東京都",
			locality: "千代田区",
		});
	});

	it("formats an area without lines or postal code", () => {
		expect(formatArea(TW, "en")).toBe("臺北市中正區");
		expect(
			formatArea({ ...TW, locality: "x", administrativeArea: "x" }, "en"),
		).toBe("");
		expect(formatArea(JP, "en")).toBe("千代田区, 東京都, Japan");
	});

	it("finds dataset entries only for a dataset country", () => {
		expect(findAdministrativeArea("TW", "63000")?.name).toBe("臺北市");
		expect(findAdministrativeArea("JP", "63000")).toBeUndefined();
		expect(findLocality("TW", "63000050")?.administrativeArea).toBe("63000");
		expect(findLocality("JP", "63000050")).toBeUndefined();
	});
});
