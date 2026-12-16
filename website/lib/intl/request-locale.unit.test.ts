import { describe, expect, it } from "vitest";
import { requestLocale } from "./request-locale";

describe("requestLocale", () => {
	it.each([
		["locale=en", "en"],
		["locale=zh-TW", "zh-TW"],
		["locale=fr", "zh-TW"],
		["", "zh-TW"],
	])("reads %s as %s", (query, expected) => {
		expect(requestLocale(new URLSearchParams(query))).toBe(expected);
	});
});
