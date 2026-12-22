import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const BFF_ROOT = "app/(delegated)/adm";
const FORWARDER = `${BFF_ROOT}/api/_upstream.ts`;
const GATEWAY_BASE_TOKENS =
	/serverApiBase|apiBaseUrl|connectBaseUrl|gatewayHost|API_BASE/;

test("only _upstream.ts may reach the gateway from the delegated workspace", () => {
	const root = fileURLToPath(new URL("..", import.meta.url));
	const offenders = walk(join(root, BFF_ROOT), root).filter(
		(file) =>
			file !== FORWARDER &&
			GATEWAY_BASE_TOKENS.test(readFileSync(join(root, file), "utf8")),
	);
	assert.deepEqual(
		offenders,
		[],
		"a second gateway forwarder skips the timeout / header allow-list / message policy that _upstream.ts owns",
	);
	assert.match(
		readFileSync(join(root, FORWARDER), "utf8"),
		GATEWAY_BASE_TOKENS,
		"the single forwarder no longer builds a gateway URL — this test is now vacuous",
	);
});

function walk(dir: string, root: string): string[] {
	const out: string[] = [];
	let entries: string[];
	try {
		entries = readdirSync(dir);
	} catch {
		return out;
	}
	for (const entry of entries) {
		const full = join(dir, entry);
		if (statSync(full).isDirectory()) out.push(...walk(full, root));
		else if (/\.(ts|tsx)$/.test(entry)) out.push(relative(root, full));
	}
	return out;
}
