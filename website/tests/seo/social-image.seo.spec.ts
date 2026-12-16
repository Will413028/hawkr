import { expect, test } from "@playwright/test";
import { metaFromHtml } from "./_helpers";

const SHARE_IMAGE_PATH = "/opengraph-image";

const INHERITING = [
	"/search?q=test",
	"/login",
	"/cart",
	"/payment/return",
	"/seller/onboarding",
	"/products/99999999",
	"/this-route-does-not-exist",
] as const;

const DECLARING = ["/", "/about", "/faq", "/market/products"] as const;

for (const route of [...INHERITING, ...DECLARING]) {
	test(`${route} has a share picture and a twitter card that mirrors it`, async ({
		request,
	}) => {
		const response = await request.get(route, { maxRedirects: 0 });
		expect(
			[200, 404],
			`${route} answered ${response.status()} — expected a rendered document`,
		).toContain(response.status());

		const html = await response.text();
		const image = metaFromHtml(html, "og:image");
		expect(image, `${route} has no og:image`).toBeTruthy();
		expect(
			new URL(image ?? "").pathname,
			`${route}: og:image is not the site card`,
		).toBe(SHARE_IMAGE_PATH);
		expect(metaFromHtml(html, "twitter:image"), `${route}: twitter:image`).toBe(
			image,
		);
	});
}

for (const route of INHERITING) {
	test(`${route} describes its share picture`, async ({ request }) => {
		const response = await request.get(route, { maxRedirects: 0 });
		const html = await response.text();
		expect(metaFromHtml(html, "og:image:width"), `${route}`).toBe("1200");
		expect(metaFromHtml(html, "og:image:height"), `${route}`).toBe("630");
		expect(metaFromHtml(html, "og:image:type"), `${route}`).toBe("image/png");
		expect(metaFromHtml(html, "og:image:alt"), `${route}`).toBeTruthy();
		expect(metaFromHtml(html, "twitter:image:width"), `${route}`).toBe("1200");
		expect(metaFromHtml(html, "twitter:image:alt"), `${route}`).toBeTruthy();
	});
}

test("the route list still reaches both shapes it is meant to cover", () => {
	expect(INHERITING.length).toBeGreaterThanOrEqual(7);
	expect(DECLARING.length).toBeGreaterThanOrEqual(3);
	expect(
		new Set([...INHERITING, ...DECLARING]).size,
		"duplicate routes overstate what is covered",
	).toBe(INHERITING.length + DECLARING.length);
});
