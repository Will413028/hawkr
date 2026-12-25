/** @vitest-environment jsdom */

import { afterEach, describe, expect, it } from "vitest";
import { readCheckoutDraft, writeCheckoutDraft } from "./draft";

const RECIPIENT = {
	addressId: "a1",
	name: "王小明",
	phone: "0912000000",
	regionCode: "TW",
	postalCode: "100",
	administrativeArea: "63000",
	locality: "63000050",
	addressLines: ["一號"],
};

const draft = (recipient: typeof RECIPIENT) => ({
	version: 3 as const,
	createdAt: 1,
	stores: [
		{ storeId: "1", name: "甲店", skuIds: ["s"], shippingOptionHandle: "" },
	],
	recipient,
	notes: {},
});

afterEach(() => {
	window.localStorage.clear();
	window.sessionStorage.clear();
});

describe("stored recipient", () => {
	it("is kept when it names a country", () => {
		writeCheckoutDraft(draft(RECIPIENT));
		expect(readCheckoutDraft()?.recipient).toEqual(RECIPIENT);
	});

	it("is dropped when it predates the country", () => {
		const { regionCode: _regionCode, ...old } = RECIPIENT;
		writeCheckoutDraft(draft(old as typeof RECIPIENT));
		expect(readCheckoutDraft()?.recipient).toBeUndefined();
	});
});
