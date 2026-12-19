import { MoneyError } from "@hawkr/api/proto/money";
import { describe, expect, it } from "vitest";
import {
	minorNumber,
	minorUnits,
	minorUnitsOrUndefined,
	minorUnitsOrZero,
} from "./minor-units";

const usd = { currencyCode: "USD", units: BigInt(12), nanos: 340_000_000 };
const twd = { currencyCode: "TWD", units: BigInt(1280), nanos: 0 };

describe("minor-units", () => {
	it("reads TWD as whole units", () => {
		expect(minorNumber(twd)).toBe(1280);
		expect(minorUnits(twd)).toBe(BigInt(1280));
		expect(minorUnitsOrUndefined(twd)).toBe(BigInt(1280));
		expect(minorUnitsOrZero(undefined)).toBe(BigInt(0));
	});

	it("refuses a currency that is not shown as whole TWD units instead of printing it as NT$", () => {
		expect(() => minorNumber(usd)).toThrow(MoneyError);
		expect(() => minorUnits(usd)).toThrow(MoneyError);
		expect(() => minorUnitsOrUndefined(usd)).toThrow(MoneyError);
		expect(() => minorUnitsOrZero(usd)).toThrow(MoneyError);
	});
});
