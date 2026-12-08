import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { metaFromHtml } from "../seo/_helpers";

const APP = fileURLToPath(new URL("../../.next/server/app/", import.meta.url));

function page(file: string): string {
	assert.ok(
		existsSync(`${APP}${file}`),
		`${file} is not in .next/server/app: run \`pnpm run build\` first`,
	);
	return readFileSync(`${APP}${file}`, "utf8");
}

const INHERITING = ["zh-TW/cart.html", "zh-TW/account/addresses.html"];

const DECLARING = ["zh-TW/about.html", "zh-TW/faq.html"];

for (const file of [...INHERITING, ...DECLARING]) {
	test(`${file} has a share picture, and the twitter card mirrors it`, () => {
		const html = page(file);
		const image = metaFromHtml(html, "og:image");
		assert.ok(image, `${file} has no og:image`);
		assert.equal(new URL(image).pathname, "/opengraph-image");
		assert.equal(metaFromHtml(html, "twitter:image"), image);
	});
}

for (const file of INHERITING) {
	test(`${file} describes its share picture`, () => {
		const html = page(file);
		assert.equal(metaFromHtml(html, "og:image:width"), "1200");
		assert.equal(metaFromHtml(html, "og:image:height"), "630");
		assert.equal(metaFromHtml(html, "og:image:type"), "image/png");
		assert.ok(metaFromHtml(html, "og:image:alt"));
		assert.equal(metaFromHtml(html, "twitter:image:width"), "1200");
		assert.ok(metaFromHtml(html, "twitter:image:alt"));
	});
}

test("the app-wide 404 keeps the picture the file convention publishes (it shares the file's segment)", () => {
	const html = page("_not-found.html");
	const image = metaFromHtml(html, "og:image");
	assert.ok(image, "the app-wide 404 has no og:image");
	assert.equal(new URL(image).pathname, "/opengraph-image");
	assert.equal(metaFromHtml(html, "og:image:width"), "1200");
	assert.equal(metaFromHtml(html, "twitter:image"), image);
});
