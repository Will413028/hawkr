import assert from "node:assert/strict";
import { test } from "node:test";
import { validateBuyerDesiredRange } from "../features/procurement-assistant/rfq-guidance";
import { errorRef } from "../lib/errors/coded";

test("買家希望區間只做本地格式檢查", () => {
	assert.equal(validateBuyerDesiredRange("", ""), null);
	assert.equal(validateBuyerDesiredRange("32000", "43000"), null);
	assert.deepEqual(
		validateBuyerDesiredRange("43000", "32000"),
		errorRef("procurement.rangeOrder"),
	);
	for (const [lower, upper] of [
		["-1", "20"],
		["abc", "20"],
		["10", "Infinity"],
	] as const) {
		assert.deepEqual(
			validateBuyerDesiredRange(lower, upper),
			errorRef("procurement.rangeAmountInvalid"),
		);
	}
});
