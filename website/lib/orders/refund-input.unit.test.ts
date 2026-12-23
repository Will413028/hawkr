import { describe, expect, it } from "vitest";
import {
	parseAmountMinor,
	sellerRefundProblems,
	shortRefundProblems,
} from "./refund-input";

const check = (amount: number, reason = "拆封", photoCount = 1) =>
	shortRefundProblems({
		amount: BigInt(amount),
		refundable: BigInt(101),
		reason,
		photoCount,
	});

describe("partial refund input", () => {
	it("accepts from half of the refundable amount, rounded up, to all of it", () => {
		expect(check(50)).toEqual({ amount: "tooLow" });
		expect(check(51)).toEqual({});
		expect(check(101, "", 0)).toEqual({});
		expect(check(102)).toEqual({ amount: "exceeds" });
	});

	it("requires a reason and a photo below the full amount", () => {
		expect(check(60, " ", 0)).toEqual({
			reason: "required",
			photos: "required",
		});
	});

	it("parses amounts by the currency's decimals", () => {
		expect(parseAmountMinor("60", "TWD")).toBe(BigInt(60));
		expect(parseAmountMinor("abc", "TWD")).toBeUndefined();
		expect(parseAmountMinor("1.5", "USD")).toBe(BigInt(150));
	});
});

describe("seller-initiated refund input", () => {
	const check = (amount: number, reason = "補償") =>
		sellerRefundProblems({
			amount: BigInt(amount),
			refundable: BigInt(101),
			reason,
		});

	it("takes any amount above zero up to what is left, with no floor", () => {
		expect(check(1)).toEqual({});
		expect(check(101)).toEqual({});
		expect(check(0)).toEqual({ amount: "invalid" });
		expect(check(102)).toEqual({ amount: "exceeds" });
	});

	it("requires a reason", () => {
		expect(check(10, "  ")).toEqual({ reason: "required" });
	});
});
