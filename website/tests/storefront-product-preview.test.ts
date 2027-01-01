import assert from "node:assert/strict";
import test from "node:test";
import { productIdFromStorefrontPreviewHref } from "../features/seller-center/preview/storefrontProductPreview";

test("storefront preview accepts only canonical public product hrefs", () => {
	const id = "0192a000-0000-7000-8000-000000000500";
	assert.equal(productIdFromStorefrontPreviewHref(`/products/${id}`), id);
	assert.equal(productIdFromStorefrontPreviewHref(`/products/${id}/`), id);
	assert.equal(
		productIdFromStorefrontPreviewHref(`/products/%30${id.slice(1)}`),
		id,
	);

	for (const href of [
		null,
		"//example.com/products/500",
		"https://example.com/products/500",
		"/products/500?from=preview",
		"/products/500#detail",
		"/products/",
		"/products/%E0%A4%A",
		"/products/500%2Freviews",
		"/sellers/10/products/500",
	]) {
		assert.equal(
			productIdFromStorefrontPreviewHref(href),
			null,
			href ?? "null",
		);
	}
});
