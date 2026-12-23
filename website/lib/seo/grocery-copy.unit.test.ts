import { readdirSync, readFileSync } from "node:fs";
import { expect, it } from "vitest";

const GROCERY_COPY =
	/小農|生鮮|產地直送|當季蔬果|食材|fresh produce|small farms|local farms/i;

const root = new URL("../../", import.meta.url);

const FILES = [
	"messages/zh-TW.json",
	"messages/en.json",
	"app/manifest.ts",
	...readdirSync(new URL("lib/seo/", root))
		.filter((name) => name.endsWith(".ts") && !name.endsWith(".test.ts"))
		.map((name) => `lib/seo/${name}`),
];

it("site copy, SEO metadata and the manifest describe general e-commerce", () => {
	const offenders = FILES.flatMap((file) =>
		readFileSync(new URL(file, root), "utf8")
			.split("\n")
			.flatMap((line, index) =>
				GROCERY_COPY.test(line) ? [`${file}:${index + 1} ${line.trim()}`] : [],
			),
	);

	expect(offenders).toEqual([]);
});
