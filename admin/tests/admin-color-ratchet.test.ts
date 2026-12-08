import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

const STYLE_ROOTS = ["src/styles", "src/app/globals.css"];
const BASELINE = "tests/fixtures/admin-color-baseline.json";
const HEX = /#[0-9a-fA-F]{3,8}\b/gu;

async function collectCssFiles(target: string): Promise<string[]> {
	const entries = await readdir(target, {
		withFileTypes: true,
		recursive: true,
	}).catch(() => null);
	if (entries === null) return target.endsWith(".css") ? [target] : [];
	return entries
		.filter((e) => e.isFile() && e.name.endsWith(".css"))
		.map((e) => path.join(e.parentPath ?? target, e.name));
}

test("樣式檔不得引入 baseline 以外的新色值", async () => {
	const files = (
		await Promise.all(STYLE_ROOTS.map((r) => collectCssFiles(r)))
	).flat();
	assert.ok(
		files.length > 0,
		"一個樣式檔都沒掃到——目錄結構改了就要同步改這支測試，不是刪掉它",
	);

	const baseline = new Set<string>(
		JSON.parse(await readFile(BASELINE, "utf8")) as string[],
	);
	assert.ok(baseline.size > 0, "baseline 是空的，等於這支測試什麼都沒守");

	const offenders = new Map<string, string[]>();
	for (const file of files) {
		for (const raw of (await readFile(file, "utf8")).match(HEX) ?? []) {
			const hex = raw.toLowerCase();
			if (baseline.has(hex)) continue;
			offenders.set(hex, [...(offenders.get(hex) ?? []), file]);
		}
	}

	assert.deepEqual(
		[...offenders.entries()].map(
			([hex, where]) => `${hex} ← ${where.join(", ")}`,
		),
		[],
		"出現了 baseline 以外的色值。先確認沒有現成 token 或既有值可用；" +
			`真的需要新色，把它加進 ${BASELINE} 並在 PR 說明理由。`,
	);
});
