import { expect, test } from "@playwright/test";
import { defaultLocale } from "@/lib/intl/locales";
import { productUrl, sellerUrl } from "@/lib/seo/urls";
import {
	canonicalFromHtml,
	discoverLiveEntity,
	imgTagsMissingAlt,
	jsonLdTypes,
	parseJsonLdFromHtml,
	resolveSellerCanonicalId,
} from "./_helpers";

test("PDP template: self-canonical, Product + BreadcrumbList JSON-LD, img alt", async ({
	request,
}) => {
	const id = await discoverLiveEntity(request, "product");
	test.skip(
		id === null,
		"no live product reachable from the dev gateway — entity gate skipped (NOT a pass)",
	);
	if (id === null) return;

	const res = await request.get(`/products/${id}`, { maxRedirects: 0 });
	expect(res.status(), "PDP should serve 200").toBe(200);
	const html = await res.text();

	expect(canonicalFromHtml(html)).toBe(productUrl(id, defaultLocale));

	const types = jsonLdTypes(parseJsonLdFromHtml(html));
	expect(types.has("Product"), "PDP must emit Product JSON-LD").toBeTruthy();
	expect(types.has("BreadcrumbList")).toBeTruthy();

	expect(
		imgTagsMissingAlt(html),
		"PDP <img> tag indices missing an alt attribute",
	).toEqual([]);
});

test("seller template: self-canonical, ProfilePage + BreadcrumbList JSON-LD", async ({
	request,
}) => {
	const id = await discoverLiveEntity(request, "seller");
	test.skip(
		id === null,
		"no live seller reachable from the dev gateway — entity gate skipped (NOT a pass)",
	);
	if (id === null) return;

	const canonicalId = await resolveSellerCanonicalId(request, id);

	const res = await request.get(`/sellers/${canonicalId}`, {
		maxRedirects: 0,
	});
	expect(res.status(), "seller storefront should serve 200").toBe(200);
	const html = await res.text();

	expect(canonicalFromHtml(html)).toBe(sellerUrl(canonicalId, defaultLocale));

	const types = jsonLdTypes(parseJsonLdFromHtml(html));
	expect(types.has("ProfilePage")).toBeTruthy();
	expect(types.has("BreadcrumbList")).toBeTruthy();
});
