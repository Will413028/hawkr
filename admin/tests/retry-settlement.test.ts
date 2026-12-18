import assert from "node:assert/strict";
import test from "node:test";
import { NOTE_MAX_RUNES } from "../src/app/admin/anomalies/resolve-anomaly";
import {
	RETRY_INVALID_TEXT,
	RETRY_TEXT,
	retryOrderSettlementRequest,
	validateRetryNote,
} from "../src/app/admin/anomalies/retry-settlement";

test("the note is required, measured after Go-style trim in runes, at most 255", () => {
	assert.equal(validateRetryNote(" \u3000 "), "note");
	assert.equal(validateRetryNote("字".repeat(NOTE_MAX_RUNES)), null);
	assert.equal(
		validateRetryNote("字".repeat(NOTE_MAX_RUNES + 1)),
		"noteTooLong",
	);
	assert.equal(validateRetryNote(` ${"😀".repeat(NOTE_MAX_RUNES)} `), null);
	assert.match(RETRY_INVALID_TEXT.note, /備註/);
});

test("the request carries the order id and the trimmed note", () => {
	assert.deepEqual(retryOrderSettlementRequest("po1", "  已排除  "), {
		paymentOrderId: "po1",
		note: "已排除",
	});
});

test("the dialog strings follow the design table", () => {
	assert.equal(RETRY_TEXT.button, "重新嘗試");
	assert.equal(RETRY_TEXT.title, "重新嘗試這張訂單");
	assert.equal(RETRY_TEXT.confirm, "確認重新嘗試");
	assert.equal(RETRY_TEXT.cancel, "取消");
	assert.equal(RETRY_TEXT.success, "已排入處理。");
});
