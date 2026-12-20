import assert from "node:assert/strict";
import test from "node:test";
import { MoneyError } from "@hawkr/api/proto/money";
import { chosenCurrency, requireCurrency } from "../src/lib/currency-choice";

test("a single available currency is chosen automatically", () => {
	assert.equal(chosenCurrency(["TWD"], undefined), "TWD");
});

test("several available currencies need an explicit pick from the list", () => {
	assert.equal(chosenCurrency(["TWD", "EUR"], undefined), undefined);
	assert.equal(chosenCurrency(["TWD", "EUR"], "EUR"), "EUR");
	assert.equal(chosenCurrency(["TWD", "EUR"], "GBP"), undefined);
	assert.equal(chosenCurrency([], undefined), undefined);
});

test("a missing currency is refused instead of defaulted", () => {
	assert.equal(requireCurrency("TWD"), "TWD");
	assert.throws(() => requireCurrency(undefined), MoneyError);
	assert.throws(() => requireCurrency(""), MoneyError);
});
