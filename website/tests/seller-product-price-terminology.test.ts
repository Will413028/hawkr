import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { emptyDraft, validateDraft } from "../features/product-editor/model";

test("product editor labels the selling price 售價 and the list price 原價", () => {
	const messages = JSON.parse(
		readFileSync(new URL("../messages/zh-TW.json", import.meta.url), "utf8"),
	);
	assert.match(messages.productEditor.options.price, /^售價/);
	assert.match(messages.productEditor.options.compareAt, /^原價/);
	assert.match(messages.productEditor.issues.priceInvalid, /售價/);
	assert.match(messages.productEditor.issues.compareAtInvalid, /原價/);
});

test("price validation reports a missing price and a compare-at price not above the selling price", () => {
	const missing = validateDraft(emptyDraft()).map((i) => i.code);
	assert.ok(missing.includes("priceInvalid"));

	const draft = {
		...emptyDraft(),
		skus: { "": { price: "100", compareAt: "100", stock: "0" } },
	};
	assert.ok(validateDraft(draft).some((i) => i.code === "compareAtInvalid"));
});
