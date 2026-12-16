import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fileURLToPath } from "node:url";

function read(path: string): string {
	return readFileSync(
		fileURLToPath(new URL(`../${path}`, import.meta.url)),
		"utf8",
	);
}

const NATIVE_LINK_USERS = [
	"features/procurement-assistant/AssistantWorkspace.tsx",
	"features/procurement-assistant/CandidateBrowser.tsx",
] as const;

for (const file of NATIVE_LINK_USERS) {
	test(`${file} links through next/link with the prefix, not the shared Link`, () => {
		const source = read(file);
		assert.match(source, /import Link from "@\/lib\/intl\/native-link";/);
		assert.doesNotMatch(source, /from "next\/link"/);
		assert.doesNotMatch(
			source,
			/import Link from "@\/components\/shared\/Link"/,
		);
	});
}
