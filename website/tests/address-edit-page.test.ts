import assert from "node:assert/strict";
import test, { mock } from "node:test";

mock.module("@/features/account/screens/addresses/AddressFormClient", {
	defaultExport: () => null,
});

test("the address edit page edits the address named in the URL", async () => {
	const { default: Page } = await import(
		"../app/[locale]/(account)/account/addresses/[id]/edit/page"
	);
	const id = "0192a000-0000-7000-8000-000000000101";
	const element = await Page({ params: Promise.resolve({ id }) });
	assert.deepEqual(element.props, { mode: "edit", initialId: id });
});
