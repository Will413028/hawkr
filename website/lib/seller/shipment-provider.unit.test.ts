import { describe, expect, it } from "vitest";
import {
	formatShippingMethodLabel,
	normalizeShippingMethod,
	SHIPPING_METHOD_LABEL,
	ShippingMethod,
} from "@/lib/codemeta/enums";

const UNKNOWN_VALUES = ["", "3999", "SOME_NEW_CARRIER", "宅急便"] as const;

describe("normalizeShippingMethod", () => {
	it("CodeMeta 的四個 value 全部認得（含 3005）", () => {
		for (const value of Object.values(ShippingMethod)) {
			expect(normalizeShippingMethod(value)).toBe(value);
		}
	});

	it("歷史別名正規化到對應的 CodeMeta value", () => {
		expect(normalizeShippingMethod("TAQBIN")).toBe(ShippingMethod.TAQBIN);
		expect(normalizeShippingMethod("home")).toBe(ShippingMethod.TAQBIN);
		expect(normalizeShippingMethod("宅配")).toBe(ShippingMethod.TAQBIN);
		expect(normalizeShippingMethod("CVS_7_11")).toBe(
			ShippingMethod.SEVEN_ELEVEN_STORE_PICKUP,
		);
	});

	it("[禁 fallback] 認不得就回 undefined，不得落到任何既有 provider", () => {
		for (const raw of UNKNOWN_VALUES) {
			expect(normalizeShippingMethod(raw)).toBeUndefined();
		}
	});
});

describe("formatShippingMethodLabel", () => {
	it("[禁 fallback] 空值不得憑空捏造一個物流商（舊版回「宅配」）", () => {
		for (const empty of ["", undefined, null, "   "]) {
			const label = formatShippingMethodLabel(empty);
			expect(label).toBe("—");
			expect(Object.values(SHIPPING_METHOD_LABEL)).not.toContain(label);
		}
	});

	it("認得的碼查 CodeMeta 標籤；3005 不得顯示成 7-11 店到店", () => {
		expect(formatShippingMethodLabel(ShippingMethod.TAQBIN)).toBe(
			SHIPPING_METHOD_LABEL[ShippingMethod.TAQBIN],
		);
		expect(formatShippingMethodLabel(ShippingMethod.MERCHANT_DELIVERY)).toBe(
			SHIPPING_METHOD_LABEL[ShippingMethod.MERCHANT_DELIVERY],
		);
		expect(
			formatShippingMethodLabel(ShippingMethod.MERCHANT_DELIVERY),
		).not.toBe(SHIPPING_METHOD_LABEL[ShippingMethod.SEVEN_ELEVEN_STORE_PICKUP]);
	});

	it("認不得的碼照顯原碼，不猜也不隱藏", () => {
		expect(formatShippingMethodLabel("3999")).toBe("3999");
		expect(formatShippingMethodLabel("SOME_NEW_CARRIER")).toBe(
			"SOME_NEW_CARRIER",
		);
	});
});
