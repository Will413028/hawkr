import assert from "node:assert/strict";
import { test } from "node:test";
import {
	answerMaxLength,
	validateFreeTextAnswer,
} from "../features/procurement-assistant/answer-validation";
import { errorRef } from "../lib/errors/coded";

test("一般文字 slot 接受自然語答案，但保留 200 字上限", () => {
	assert.equal(validateFreeTextAnswer("item", "帆布托特包"), null);
	assert.deepEqual(
		validateFreeTextAnswer("item", "果".repeat(201)),
		errorRef("procurement.answerTooLong", { max: 200 }),
	);
});

test("quantity 與 budget 的 /answers 值必須是純數字，避免真後端 strconv.Atoi 422", () => {
	assert.equal(validateFreeTextAnswer("quantity", "30"), null);
	assert.deepEqual(
		validateFreeTextAnswer("quantity", "30 箱"),
		errorRef("procurement.answerDigitsOnly", { field: "quantity" }),
	);
	assert.equal(validateFreeTextAnswer("budget_per_unit", "800"), null);
	assert.deepEqual(
		validateFreeTextAnswer("budget_per_unit", "0"),
		errorRef("procurement.answerOutOfRange", {
			field: "budget_per_unit",
			max: 10_000_000,
		}),
	);
});

test("空答案與超出後端 domain 上限會在送出前就近說明", () => {
	assert.deepEqual(
		validateFreeTextAnswer("quantity", ""),
		errorRef("procurement.answerEmpty"),
	);
	assert.deepEqual(
		validateFreeTextAnswer("quantity", "1000001"),
		errorRef("procurement.answerOutOfRange", {
			field: "quantity",
			max: 1_000_000,
		}),
	);
	assert.deepEqual(
		validateFreeTextAnswer("budget_per_unit", "10000001"),
		errorRef("procurement.answerOutOfRange", {
			field: "budget_per_unit",
			max: 10_000_000,
		}),
	);
});

test("規格的上限是 500 字，輸入框與送出前檢查用同一個來源", () => {
	assert.equal(answerMaxLength("spec"), 500);
	assert.equal(answerMaxLength("item"), 200);
	assert.equal(validateFreeTextAnswer("spec", "果".repeat(500)), null);
	assert.deepEqual(
		validateFreeTextAnswer("spec", "果".repeat(501)),
		errorRef("procurement.answerTooLong", { max: 500 }),
	);
});
