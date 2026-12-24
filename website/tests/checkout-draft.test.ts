import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";

function makeStorage() {
	const store: Record<string, string> = {};
	return {
		store,
		getItem: (k: string) => (k in store ? store[k] : null),
		setItem: (k: string, v: string) => {
			store[k] = String(v);
		},
		removeItem: (k: string) => {
			delete store[k];
		},
	};
}

let ls = makeStorage();
let ss = makeStorage();

beforeEach(() => {
	ls = makeStorage();
	ss = makeStorage();
	(globalThis as { window?: unknown }).window = {
		localStorage: ls,
		sessionStorage: ss,
	};
});

afterEach(() => {
	delete (globalThis as { window?: unknown }).window;
});

const LS_KEY = "hawkr:checkout:draft";
const SS_KEY = "hawkr:checkout:draft-pii";

function baseDraft() {
	return {
		version: 3 as const,
		createdAt: 1,
		stores: [
			{
				storeId: "s1",
				name: "Seller",
				skuIds: ["sku1"],
				shippingOptionHandle: "",
			},
		],
		notes: {},
	};
}

const RECIPIENT = {
	addressId: "a1",
	name: "A",
	phone: "0912000000",
	regionCode: "TW",
	postalCode: "100",
	administrativeArea: "63000",
	locality: "63000030",
	addressLines: ["信義路 1 號"],
};

test("writeCheckoutDraft keeps recipient PII out of localStorage", async () => {
	const { writeCheckoutDraft } = await import("../lib/checkout/draft");
	writeCheckoutDraft({
		...baseDraft(),
		recipient: RECIPIENT,
		notes: { s1: "請放管理室" },
	});
	const lsRaw = ls.store[LS_KEY];
	assert.ok(lsRaw, "base draft written to localStorage");
	assert.equal(
		lsRaw.includes("0912000000"),
		false,
		"phone must NOT be persisted in localStorage",
	);
	assert.equal(lsRaw.includes("請放管理室"), false);
	assert.ok(
		ss.store[SS_KEY]?.includes("0912000000"),
		"phone in sessionStorage",
	);
});

test("readCheckoutDraft merges localStorage base with sessionStorage PII", async () => {
	const { writeCheckoutDraft, readCheckoutDraft } = await import(
		"../lib/checkout/draft"
	);
	writeCheckoutDraft({
		...baseDraft(),
		recipient: RECIPIENT,
		notes: { s1: "請放管理室" },
	});
	const got = readCheckoutDraft();
	assert.equal(got?.recipient?.phone, "0912000000");
	assert.deepEqual(got?.stores[0]?.skuIds, ["sku1"]);
	assert.equal(got?.notes.s1, "請放管理室");
});

test("readCheckoutDraft drops a stored recipient without a region", async () => {
	const { writeCheckoutDraft, readCheckoutDraft } = await import(
		"../lib/checkout/draft"
	);
	const { regionCode: _regionCode, ...old } = RECIPIENT;
	writeCheckoutDraft({
		...baseDraft(),
		recipient: old as typeof RECIPIENT,
	});
	const got = readCheckoutDraft();
	assert.ok(got);
	assert.equal(got.recipient, undefined);
});

test("clearCheckoutDraft removes both the base and the PII", async () => {
	const { writeCheckoutDraft, clearCheckoutDraft } = await import(
		"../lib/checkout/draft"
	);
	writeCheckoutDraft({
		...baseDraft(),
		recipient: RECIPIENT,
		notes: { s1: "請放管理室" },
	});
	clearCheckoutDraft();
	assert.equal(LS_KEY in ls.store, false);
	assert.equal(SS_KEY in ss.store, false);
});
