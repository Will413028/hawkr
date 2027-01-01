import assert from "node:assert/strict";
import test from "node:test";
import { extractLiveEntityId } from "./seo/_helpers";

test("live seller discovery reads the store of the first product", () => {
	assert.equal(
		extractLiveEntityId(
			{ products: [{ store: { id: "7487768729113814280" } }] },
			"seller",
		),
		"7487768729113814280",
	);
});

test("live entity discovery keeps product ids and empty results distinct", () => {
	const id = "0190a000-0000-7000-8000-000000000042";
	assert.equal(extractLiveEntityId({ products: [{ id }] }, "product"), id);
	assert.equal(extractLiveEntityId({ products: [] }, "seller"), null);
});
