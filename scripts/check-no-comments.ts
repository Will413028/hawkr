import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { parseSync } from "oxc-parser";

const directive =
	/^(!|\/\s*<reference|\s*@ts-(expect-error|ignore|nocheck)|\s*biome-ignore|\s*eslint-|\*?\s*@vitest-environment|\*?\s*@jsx(Runtime|ImportSource|Frag)?\b)/;

export function generated(path: string, source: string): boolean {
	if (/(^|\/)gen\/|\.gen\.|\.generated\.|next-env\.d\.ts$|mockServiceWorker\.js$/.test(path)) return true;
	return /@generated|Code generated .*DO NOT EDIT/.test(source.slice(0, 600));
}

export function comments(path: string, source: string): string[] {
	if (generated(path, source)) return [];
	const result = parseSync(path, source);
	if (result.errors.length > 0) {
		return [`${path}: 解析失敗：${result.errors[0].message}`];
	}
	const found: string[] = [];
	for (const c of result.comments) {
		if (directive.test(c.value)) continue;
		const line = source.slice(0, c.start).split("\n").length;
		found.push(`${path}:${line}: ${source.slice(c.start, c.end).split("\n")[0]}`);
	}
	return found;
}

function main(root: string): number {
	const files = execFileSync("git", ["ls-files", "-z", "*.ts", "*.tsx", "*.js", "*.jsx", "*.mjs", "*.cjs"], {
		cwd: root,
		encoding: "utf8",
		maxBuffer: 1 << 28,
	})
		.split("\0")
		.filter((f) => f !== "" && !f.includes("node_modules/"));
	const found = files.flatMap((f) => comments(f, readFileSync(join(root, f), "utf8")));
	if (found.length > 0) {
		console.error(
			`手寫的 TS／JS 不寫註解（根目錄 AGENTS.md「註解」），理由放 commit、PR 或設計文件：\n${found.join("\n")}`,
		);
		return 1;
	}
	console.log(`檢查 ${files.length} 個檔，沒有註解。`);
	return 0;
}

if (import.meta.main) process.exit(main(process.argv[2] ?? process.cwd()));
