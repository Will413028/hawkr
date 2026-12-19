import { create } from "@bufbuild/protobuf";
import {
	BuyerRequestedRangeSchema,
	PreviewRfqPriceResponseSchema,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { describe, expect, it } from "vitest";
import zhTW from "@/messages/zh-TW.json";
import {
	buyerCurrencyName,
	buyerCurrencySymbol,
	formatBuyerAmount,
} from "./buyer-currency";
import {
	pricePreviewFromProto,
	validateBuyerDesiredRange,
} from "./rfq-price-contract";

const t = (
	key: "rangeLowerInvalid" | "rangeUpperInvalid",
	values: { currency: string },
) => zhTW.procurementAssistant[key].replace("{currency}", values.currency);

describe("buyer currency labels follow the server currency", () => {
	it("labels TWD as NT$ and 新台幣", () => {
		expect(buyerCurrencySymbol("TWD")).toBe("NT$");
		expect(buyerCurrencyName("TWD")).toBe("新台幣");
		expect(formatBuyerAmount("12000", "TWD")).toBe("NT$12,000");
	});

	it("does not show NT$ or 新台幣 for another currency", () => {
		expect(buyerCurrencySymbol("USD")).not.toContain("NT$");
		expect(buyerCurrencyName("USD")).not.toContain("新台幣");
		expect(formatBuyerAmount("12000", "USD")).not.toContain("NT$");
		const message = validateBuyerDesiredRange("abc", "2", "USD", "zh-TW", t);
		expect(message).not.toBeNull();
		expect(message).not.toContain("新台幣");
		expect(message).toContain(buyerCurrencyName("USD"));
	});

	it("uses the TWD wording in the validation message for TWD", () => {
		expect(validateBuyerDesiredRange("0", "2", "TWD", "zh-TW", t)).toBe(
			"希望下限須為大於 0 的新台幣整數。",
		);
		expect(validateBuyerDesiredRange("1", "x", "TWD", "zh-TW", t)).toBe(
			"希望上限須為大於 0 的新台幣整數。",
		);
	});

	it("shows no symbol or name before the server has told the currency", () => {
		expect(buyerCurrencySymbol("")).toBe("");
		expect(buyerCurrencyName("")).toBe("");
	});

	it("價格試算的回應帶入伺服器給的買家幣別", () => {
		const preview = pricePreviewFromProto(
			create(PreviewRfqPriceResponseSchema, {
				buyerCurrencyCode: "TWD",
				buyerRequestedRange: create(BuyerRequestedRangeSchema, {
					lowerBoundAmountMinor: BigInt(100),
					upperBoundAmountMinor: BigInt(200),
				}),
			}),
		);
		expect(preview?.buyerCurrencyCode).toBe("TWD");
		expect(preview?.buyerRequestedRange.lowerBoundAmount).toBe("100");
	});
});
