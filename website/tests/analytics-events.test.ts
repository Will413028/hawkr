import assert from "node:assert/strict";
import { test } from "node:test";
import { create } from "@bufbuild/protobuf";
import { BuyerOrderSchema } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { buildPurchaseParams, roleProperty } from "../lib/analytics/events";
import { twd } from "./helpers/money";

const ORDER = create(BuyerOrderSchema, {
	orderNo: "O123",
	amounts: { payableAmount: twd(980), shippingFee: twd(80) },
	lines: [
		{
			id: "line-1",
			productId: "555",
			skuId: "777",
			productTitle: "蘋果",
			unitPrice: twd(450),
			quantity: 2,
		},
	],
});

test("buildPurchaseParams maps transaction_id, value, items, currency", () => {
	const params = buildPurchaseParams(ORDER, "TWD");
	assert.equal(params.transaction_id, "O123");
	assert.equal(params.value, 980);
	assert.equal(params.currency, "TWD");
	assert.equal(params.shipping, 80);
	assert.equal(params.items.length, 1);
	assert.equal(params.items[0].item_id, "555");
});

test("buildPurchaseParams reports the currency it is given and never invents one", () => {
	assert.equal(buildPurchaseParams(ORDER, "USD").currency, "USD");
	const bare = buildPurchaseParams(ORDER, undefined);
	assert.equal("currency" in bare, false);
	assert.equal("value" in bare, false);
	assert.equal("shipping" in bare, false);
});

test("analytics role is categorical and clears to anonymous", () => {
	assert.deepEqual(roleProperty("seller"), { role: "seller" });
	assert.deepEqual(roleProperty(null), { role: "anonymous" });
});
