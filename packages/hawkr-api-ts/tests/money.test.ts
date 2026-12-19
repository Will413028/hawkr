import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
	currencyDecimals,
	DEFAULT_CURRENCY,
	MoneyError,
	minorToMoney,
	moneyToMinor,
	moneyToNumber,
} from "../src/proto/money";

const twd = (units: number, nanos = 0, currencyCode = "TWD") => ({
	currencyCode,
	units: BigInt(units),
	nanos,
});

describe("moneyToMinor", () => {
	it("TWD 的小數位是 0：units 就是最小單位", () => {
		expect(currencyDecimals("TWD")).toBe(0);
		expect(moneyToMinor(twd(120))).toBe(BigInt(120));
		expect(moneyToNumber(twd(0))).toBe(0);
	});

	it("unknown currency throws instead of defaulting to zero decimals", () => {
		expect(() => moneyToMinor(twd(1, 0, "USD"))).toThrow(MoneyError);
		expect(() => moneyToMinor(twd(1, 0, ""))).toThrow(MoneyError);
		expect(() => currencyDecimals("twd")).toThrow(MoneyError);
	});

	it("nanos 超出小數位丟錯", () => {
		expect(() => moneyToMinor(twd(1, 500_000_000))).toThrow(MoneyError);
		expect(() => moneyToMinor(twd(0, 1))).toThrow(MoneyError);
	});

	it("nanos reaching a whole unit throws instead of adding units", () => {
		expect(() => moneyToMinor(twd(1, 1_000_000_000))).toThrow(MoneyError);
		expect(() => moneyToMinor(twd(-1, -1_000_000_000))).toThrow(MoneyError);
		expect(() => moneyToMinor(twd(0, 2_000_000_000))).toThrow(MoneyError);
	});

	it("units 與 nanos 正負號不一致丟錯", () => {
		expect(() => moneyToMinor(twd(1, -500_000_000))).toThrow(MoneyError);
		expect(() => moneyToMinor(twd(-1, 500_000_000))).toThrow(MoneyError);
	});

	it("超出安全整數的 moneyToNumber 丟錯，moneyToMinor 仍精確", () => {
		const big = {
			currencyCode: "TWD",
			units: BigInt("9007199254740993"),
			nanos: 0,
		};
		expect(moneyToMinor(big)).toBe(BigInt("9007199254740993"));
		expect(() => moneyToNumber(big)).toThrow(MoneyError);
	});
});

describe("minorToMoney", () => {
	it("往返保持幣別與最小單位", () => {
		for (const minor of [0, 1, 59, 123456]) {
			const money = minorToMoney("TWD", minor);
			expect(money).toEqual({
				currencyCode: "TWD",
				units: BigInt(minor),
				nanos: 0,
			});
			expect(moneyToNumber(money)).toBe(minor);
		}
	});

	it("表外幣別丟錯", () => {
		expect(() => minorToMoney("USD", 1)).toThrow(MoneyError);
	});
});

describe("幣別表與後端一致", () => {
	it("backend/internal/platform/money 收單清單的記帳小數位與這裡相同", () => {
		const source = readFileSync(
			new URL(
				"../../../backend/internal/platform/money/money.go",
				import.meta.url,
			),
			"utf8",
		);
		const table =
			/var currencies = map\[string\]currencyExponents\{([^}]*(?:\{[^}]*\}[^}]*)*)\n\}/.exec(
				source,
			);
		expect(table).not.toBeNull();
		const booking = new Map(
			[
				...(table?.[1] ?? "").matchAll(
					/"([A-Z]{3})":\s*\{iso:\s*\d+,\s*booking:\s*(\d+)\}/g,
				),
			].map(([, code, exponent]) => [code as string, Number(exponent)]),
		);
		expect(booking.size).toBeGreaterThan(0);
		const accepted =
			/var accepted = map\[string\]struct\{\}\{([^}]*(?:\{[^}]*\}[^}]*)*)\n\}/.exec(
				source,
			);
		expect(accepted).not.toBeNull();
		const codes = [...(accepted?.[1] ?? "").matchAll(/"([A-Z]{3})":/g)];
		expect(codes.length).toBeGreaterThan(0);
		for (const [, code] of codes) {
			expect(currencyDecimals(code as string)).toBe(
				booking.get(code as string),
			);
		}
		expect(currencyDecimals(DEFAULT_CURRENCY)).toBeDefined();
	});
});
