#!/usr/bin/env node

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const root = process.cwd();
const E2E_DIR = "tests/e2e";
const HELPER = "tests/e2e/helpers/streamed-navigation.ts";
const RAW = /waitUntil:\s*["']domcontentloaded["']/;

function findViolations(path: string, text: string): string[] {
	return text
		.split("\n")
		.flatMap((line, i) =>
			RAW.test(line)
				? [
						`${path}:${i + 1}: raw waitUntil "domcontentloaded" — use gotoStreamed/reloadStreamed from helpers/streamed-navigation.`,
					]
				: [],
		);
}

function walk(dir: string): string[] {
	const out: string[] = [];
	for (const entry of readdirSync(join(root, dir), { withFileTypes: true })) {
		const path = join(dir, entry.name);
		if (entry.isDirectory()) out.push(...walk(path));
		else if (/\.tsx?$/.test(entry.name)) out.push(path);
	}
	return out;
}

const RAW_GOTO = 'await page.goto("/", { waitUntil: "domcontentloaded" });';
const selfChecks: Array<[string, number]> = [
	[RAW_GOTO, 1],
	[`// streamed-goto-allow: asserts loader\n${RAW_GOTO}`, 1],
	['await page.goto("/", {\n  waitUntil: "domcontentloaded",\n});', 1],
	['await page.goto("/", { waitUntil: "load" });', 0],
];
if (selfChecks.some(([src, n]) => findViolations("x", src).length !== n)) {
	console.error("check-e2e-streamed-goto self-test failed.");
	process.exit(1);
}

const files = walk(E2E_DIR).filter((p) => p !== HELPER);
const failures = files.flatMap((p) =>
	findViolations(p, readFileSync(join(root, p), "utf8")),
);

if (failures.length > 0) {
	console.error(`e2e streamed-goto gate failed:\n${failures.join("\n")}`);
	process.exit(1);
}
console.log(`e2e streamed-goto gate passed (${files.length} files scanned).`);
