import { expect, test } from "@playwright/test";
import { SITE_NAME } from "@/lib/seo/metadata";
import { metaFromHtml, titleFromHtml } from "./_helpers";

const ROOT_DEFAULT_TITLE = "Hawkr — 獨立店家的線上市集";
const BRAND_SUFFIX = ` | ${SITE_NAME}`;

const ROOT_TITLE_IS_CORRECT = new Set<string>(["/"]);

const ROUTES = [
	"/",
	"/about",
	"/feed",
	"/market/products",
	"/faq",
	"/contact",
	"/seller",
	"/seller/pricing",
	"/seller-guide",
	"/privacy",
	"/terms",
	"/return-policy",
	"/user-policy",
	"/seller-terms",
	"/search?q=test",
	"/login",
	"/cart",
	"/account",
	"/account/orders",
	"/seller-center/dashboard",
	"/seller-center/orders",
	"/seller-center",
	"/products/99999999",
	"/this-route-does-not-exist",
] as const;

for (const route of ROUTES) {
	test(`${route} shares its own title, not the site's`, async ({ request }) => {
		const response = await request.get(route, {
			headers: { cookie: "hk_session=seo-route-contract" },
			maxRedirects: 0,
		});
		expect(
			[200, 404],
			`${route} answered ${response.status()} — expected a rendered document`,
		).toContain(response.status());

		const html = await response.text();
		const title = titleFromHtml(html);
		const og = metaFromHtml(html, "og:title");
		const twitter = metaFromHtml(html, "twitter:title");

		expect(title, `${route} has no <title>`).toBeTruthy();
		expect(og, `${route} has no og:title`).toBeTruthy();
		expect(twitter, `${route} has no twitter:title`).toBeTruthy();

		expect(twitter, `${route}: twitter:title no longer mirrors og:title`).toBe(
			og,
		);

		expect(
			og === title || title === `${og}${BRAND_SUFFIX}`,
			`${route}: og:title ${JSON.stringify(og)} does not correspond to ` +
				`<title> ${JSON.stringify(title)}`,
		).toBe(true);

		if (ROOT_TITLE_IS_CORRECT.has(route)) return;
		expect(
			og,
			`${route} shares the root default title — its page-specific og:title ` +
				`is missing and Next fell back to the site-wide one`,
		).not.toBe(ROOT_DEFAULT_TITLE);
	});
}

test("the route list still reaches the site it is meant to cover", () => {
	expect(
		ROUTES.length,
		"ROUTES has shrunk — a social-title regression can now hide in the gap",
	).toBeGreaterThanOrEqual(24);
	expect(
		new Set(ROUTES).size,
		"ROUTES has duplicates, so its length overstates what is covered",
	).toBe(ROUTES.length);
});

test("the exception list has not quietly grown", () => {
	expect([...ROOT_TITLE_IS_CORRECT]).toEqual(["/"]);
});
