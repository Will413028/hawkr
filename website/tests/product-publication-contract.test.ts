import assert from "node:assert/strict";
import test from "node:test";
import { derivePurchaseAvailability } from "../lib/products/publication";

test("an unavailable SKU that still has stock disables buying without offering restock", () => {
	assert.deepEqual(derivePurchaseAvailability({ available: false, stock: 9 }), {
		unavailable: true,
		canSubscribeRestock: false,
		label: "暫不可購買",
	});
});

test("an unavailable SKU with zero stock keeps the restock flow", () => {
	assert.deepEqual(derivePurchaseAvailability({ available: false, stock: 0 }), {
		unavailable: true,
		canSubscribeRestock: true,
		label: "已售完",
	});
});

test("buying follows the server's availability, not the stock count", () => {
	assert.equal(
		derivePurchaseAvailability({ available: true, stock: 0 }).unavailable,
		false,
	);
	assert.equal(
		derivePurchaseAvailability({ available: false, stock: 5 }).unavailable,
		true,
	);
});
