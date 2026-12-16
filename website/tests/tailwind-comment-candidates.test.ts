import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import tailwind from "@tailwindcss/postcss";
import postcss from "postcss";

test("no source text leaks an unparseable Tailwind candidate into globals.css", async () => {
	const entry = new URL("../styles/globals.css", import.meta.url);
	const css = await readFile(entry, "utf8");

	const result = await postcss([tailwind()]).process(css, {
		from: "styles/globals.css",
	});

	const offenders = result.css
		.split("\n")
		.filter(
			(line) =>
				line.includes("\u2026") ||
				/@media \(width (?:<=|>=|<|>) [A-Za-z][\w-]*px\)/.test(line),
		)
		.slice(0, 10);

	assert.deepEqual(
		offenders,
		[],
		`generated CSS contains an unresolved placeholder, so Lightning CSS cannot parse it.\n` +
			`Find the source with:\n` +
			`  rg -n 'NNNpx|\\[[^]]*\u2026' --glob '!node_modules/**' .\n` +
			`and rewrite the quoted class with spaces inside the brackets.\n` +
			`Offending lines:\n${offenders.join("\n")}`,
	);
});
