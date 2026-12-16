import assert from "node:assert/strict";
import test from "node:test";
import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { derivePurchaseAvailability } from "../lib/products/publication";

test("an out-of-stock SKU disables buying and offers restock", () => {
	assert.deepEqual(
		derivePurchaseAvailability(ProductAvailability.OUT_OF_STOCK),
		{
			purchasable: false,
			canSubscribeRestock: true,
			discontinued: false,
		},
	);
});

test("a discontinued SKU disables buying without offering restock", () => {
	assert.deepEqual(
		derivePurchaseAvailability(ProductAvailability.DISCONTINUED),
		{
			purchasable: false,
			canSubscribeRestock: false,
			discontinued: true,
		},
	);
});

test("an in-stock SKU is purchasable", () => {
	assert.deepEqual(derivePurchaseAvailability(ProductAvailability.IN_STOCK), {
		purchasable: true,
		canSubscribeRestock: false,
		discontinued: false,
	});
});

test("a missing or unspecified availability is never purchasable nor restockable", () => {
	for (const value of [undefined, ProductAvailability.UNSPECIFIED]) {
		const got = derivePurchaseAvailability(value);
		assert.equal(got.purchasable, false);
		assert.equal(got.canSubscribeRestock, false);
	}
});
