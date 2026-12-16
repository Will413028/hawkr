#!/usr/bin/env node

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

const workspace = readFileSync(join(root, "pnpm-workspace.yaml"), "utf8").split("\n");
const start = workspace.findIndex((l) => /^\s{2}ignoreGhsas:\s*$/.test(l));
if (start < 0 && workspace.some((l) => l.includes("ignoreGhsas"))) {
	console.error("check-audit-ignores: pnpm-workspace.yaml 的 ignoreGhsas 不是預期的區塊格式。");
	process.exit(1);
}
const ignored: string[] = [];
for (const line of start < 0 ? [] : workspace.slice(start + 1)) {
	const m = /^\s{4}-\s+(GHSA-[a-z0-9-]+)\s*$/.exec(line);
	if (!m) break;
	ignored.push(m[1]);
}

const toml = readFileSync(join(root, "osv-scanner.toml"), "utf8");
const npmBaseline = new Set<string>();
for (const block of toml.split("[[IgnoredVulns]]").slice(1)) {
	const id = /^id\s*=\s*"([^"]+)"/m.exec(block)?.[1];
	const reason = /^reason\s*=\s*"([^"]*)"/m.exec(block)?.[1] ?? "";
	if (id && reason.startsWith("基準：npm")) npmBaseline.add(id);
}

const errors: string[] = [];
if (start >= 0 && ignored.length === 0) errors.push("ignoreGhsas 是空的（解析失敗或誤刪）。");
for (const id of new Set(ignored.filter((v, i) => ignored.indexOf(v) !== i))) {
	errors.push(`${id} 重複。`);
}
for (const id of ignored) {
	if (!npmBaseline.has(id)) {
		errors.push(`${id} 不在 osv-scanner.toml 的 npm 基準；期限由 OSV 執行，請先在那裡登記（或從這裡刪除）。`);
	}
}
if (errors.length > 0) {
	console.error(`check-audit-ignores: ${errors.length} 個問題\n- ${errors.join("\n- ")}`);
	process.exit(1);
}
console.log(`check-audit-ignores: ${ignored.length} 筆 ignoreGhsas 都在 osv-scanner.toml 的 npm 基準內。`);
