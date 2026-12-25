#!/usr/bin/env node

import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript-compiler-api";

export const SCAN_ROOTS = [
	"app",
	"components",
	"features",
	"lib",
	"i18n",
	"middleware.ts",
] as const;

export const DELEGATED_SHARED_FILES: ReadonlySet<string> = new Set([
	"features/delegated-operations/state/session.ts",
]);

export function isExcluded(rel: string): boolean {
	const path = rel.split("\\").join("/");
	return isDelegatedOnly(path) || isNotProductSource(path);
}

function isDelegatedOnly(path: string): boolean {
	if (path.startsWith("app/(delegated)/")) return true;
	if (
		path.startsWith("features/delegated-operations/") &&
		!DELEGATED_SHARED_FILES.has(path)
	)
		return true;
	return false;
}

function isNotProductSource(path: string): boolean {
	if (
		path
			.split("/")
			.some((s) => s === "tests" || s === "__tests__" || s === "testing")
	)
		return true;
	const name = path.slice(path.lastIndexOf("/") + 1);
	if (DECLARATION.test(name)) return true;
	if (/\.(test|spec|unit\.test)\.[cm]?[jt]sx?$/.test(name)) return true;
	if (/\.(gen|g)\.[cm]?[jt]sx?$/.test(name)) return true;
	return false;
}

const HAN = /\p{Script=Han}/u;

const SOURCE_EXT = /\.(?:[cm]?[jt]s|[jt]sx)$/;
const DECLARATION = /\.d\.[cm]?ts$/;

function scriptKind(fileName: string): ts.ScriptKind {
	if (fileName.endsWith(".tsx")) return ts.ScriptKind.TSX;
	if (fileName.endsWith(".jsx")) return ts.ScriptKind.JSX;
	if (/\.[cm]?js$/.test(fileName)) return ts.ScriptKind.JS;
	return ts.ScriptKind.TS;
}

export function collectHanLiterals(fileName: string, text: string): string[] {
	const sf = ts.createSourceFile(
		fileName,
		text,
		ts.ScriptTarget.Latest,
		true,
		scriptKind(fileName),
	);
	const out: string[] = [];
	const add = (s: string): void => {
		if (HAN.test(s)) out.push(s);
	};
	const visit = (n: ts.Node): void => {
		if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) {
			add(n.text);
		} else if (ts.isTemplateExpression(n)) {
			add(
				n.head.text +
					n.templateSpans.map((s) => `\${}${s.literal.text}`).join(""),
			);
		} else if (ts.isJsxText(n)) {
			add(n.text.replace(/\s+/g, " ").trim());
		}
		ts.forEachChild(n, visit);
	};
	visit(sf);
	return out;
}

export type ErrorContext =
	| "new Error"
	| "throw"
	| "錯誤回呼"
	| "錯誤欄位"
	| "驗證函式"
	| "catch"
	| "措辭";

export interface ErrorSentence {
	line: number;
	func: string;
	literal: string;
	context: ErrorContext;
}

const ERROR_WORDING =
	/失敗|無法|錯誤|不可|不能|請(?!求)|必須|過大|超過|不支援|有誤|不正確|不合|逾時|稍後/;
const ERROR_CLASS = /(Error|Failure|Exception)$/;
const ERROR_CALLEE = /(error|fail|reject|invalid|warn)/i;
const ERROR_NAME = /(err|fail|invalid|problem|warning)/i;
const ERROR_FUNCTION =
	/(validat|error|invalid|problem|reason|check|failure|message)/i;

function nameOf(n: ts.Node): string {
	if (
		(ts.isFunctionDeclaration(n) ||
			ts.isMethodDeclaration(n) ||
			ts.isVariableDeclaration(n) ||
			ts.isPropertyDeclaration(n) ||
			ts.isPropertyAssignment(n) ||
			ts.isJsxAttribute(n)) &&
		n.name !== undefined
	)
		return n.name.getText();
	return "";
}

function enclosingFunction(n: ts.Node): string {
	for (let p: ts.Node | undefined = n.parent; p; p = p.parent) {
		if (
			(ts.isFunctionDeclaration(p) || ts.isMethodDeclaration(p)) &&
			p.name !== undefined
		)
			return p.name.getText();
		if (
			(ts.isArrowFunction(p) || ts.isFunctionExpression(p)) &&
			ts.isVariableDeclaration(p.parent)
		)
			return p.parent.name.getText();
		if (ts.isVariableDeclaration(p) && ts.isSourceFile(p.parent.parent.parent))
			return p.name.getText();
	}
	return "";
}

export function errorContext(literal: ts.Node): ErrorContext | null {
	let returned = false;
	for (
		let n: ts.Node = literal, p: ts.Node | undefined = n.parent;
		p;
		n = p, p = p.parent
	) {
		if (ts.isNewExpression(p) && ERROR_CLASS.test(p.expression.getText()))
			return "new Error";
		if (ts.isThrowStatement(p)) return "throw";
		if (
			ts.isCallExpression(p) &&
			p.expression !== n &&
			ERROR_CALLEE.test(p.expression.getText())
		)
			return "錯誤回呼";
		if (
			(ts.isVariableDeclaration(p) ||
				ts.isPropertyAssignment(p) ||
				ts.isPropertyDeclaration(p) ||
				ts.isJsxAttribute(p)) &&
			ERROR_NAME.test(nameOf(p))
		)
			return "錯誤欄位";
		if (ts.isReturnStatement(p)) returned = true;
		if (ts.isCatchClause(p)) return "catch";
		if (ts.isJsxElement(p) || ts.isJsxFragment(p)) return null;
		if (ts.isFunctionLike(p)) {
			const body = ts.isArrowFunction(p) && !ts.isBlock(p.body);
			if (
				(returned || body) &&
				ERROR_FUNCTION.test(enclosingFunction(n) || nameOf(p))
			)
				return "驗證函式";
			returned = false;
		}
	}
	return null;
}

export function collectErrorSentences(
	fileName: string,
	text: string,
): ErrorSentence[] {
	const sf = ts.createSourceFile(
		fileName,
		text,
		ts.ScriptTarget.Latest,
		true,
		scriptKind(fileName),
	);
	const out: ErrorSentence[] = [];
	const visit = (n: ts.Node): void => {
		let literal: string | null = null;
		if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n))
			literal = n.text;
		else if (ts.isTemplateExpression(n))
			literal =
				n.head.text +
				n.templateSpans.map((s) => `\${}${s.literal.text}`).join("");
		if (ts.isJsxText(n)) literal = n.text.replace(/\s+/g, " ").trim();
		if (literal !== null && HAN.test(literal)) {
			const context =
				errorContext(n) ?? (ERROR_WORDING.test(literal) ? "措辭" : null);
			if (context)
				out.push({
					line: sf.getLineAndCharacterOfPosition(n.getStart()).line + 1,
					func: enclosingFunction(n),
					literal,
					context,
				});
		}
		ts.forEachChild(n, visit);
	};
	visit(sf);
	return out;
}

export type Counts = Record<string, Record<string, number>>;

function cmp(a: string, b: string): number {
	return a < b ? -1 : a > b ? 1 : 0;
}

export function buildCounts(sources: ReadonlyMap<string, string>): Counts {
	const out: Counts = {};
	for (const file of [...sources.keys()].sort(cmp)) {
		if (isExcluded(file)) continue;
		const lits = collectHanLiterals(file, sources.get(file) ?? "");
		if (lits.length === 0) continue;
		const counts: Record<string, number> = {};
		for (const l of lits.sort(cmp)) counts[l] = (counts[l] ?? 0) + 1;
		out[file] = counts;
	}
	return out;
}

export interface Delta {
	file: string;
	literal: string;
	current: number;
	baseline: number;
}

export function compare(
	current: Counts,
	baseline: Counts,
): { over: Delta[]; under: Delta[] } {
	const over: Delta[] = [];
	const under: Delta[] = [];
	const files = new Set([...Object.keys(current), ...Object.keys(baseline)]);
	for (const file of [...files].sort(cmp)) {
		const c = current[file] ?? {};
		const b = baseline[file] ?? {};
		for (const literal of [
			...new Set([...Object.keys(c), ...Object.keys(b)]),
		].sort(cmp)) {
			const cur = c[literal] ?? 0;
			const base = b[literal] ?? 0;
			if (cur > base)
				over.push({ file, literal, current: cur, baseline: base });
			else if (cur < base)
				under.push({ file, literal, current: cur, baseline: base });
		}
	}
	return { over, under };
}

function globalTotals(c: Counts): Map<string, number> {
	const m = new Map<string, number>();
	for (const lits of Object.values(c))
		for (const [l, n] of Object.entries(lits)) m.set(l, (m.get(l) ?? 0) + n);
	return m;
}

export function globalIncreases(
	current: Counts,
	baseline: Counts,
): { literal: string; from: number; to: number }[] {
	const cur = globalTotals(current);
	const base = globalTotals(baseline);
	const increases: { literal: string; from: number; to: number }[] = [];
	for (const [literal, to] of [...cur].sort((a, b) => cmp(a[0], b[0]))) {
		const from = base.get(literal) ?? 0;
		if (to > from) increases.push({ literal, from, to });
	}
	return increases;
}

export function canUpdate(
	current: Counts,
	baseline: Counts,
): { ok: boolean; increases: { literal: string; from: number; to: number }[] } {
	const increases = globalIncreases(current, baseline);
	return { ok: increases.length === 0, increases };
}

export function runBaselineAgainst(
	current: Counts,
	previous: Counts,
): RunResult {
	const increases = globalIncreases(current, previous);
	if (increases.length > 0) {
		return {
			code: 1,
			lines: [
				"baseline 不得在 PR 中變大：下列字面值的全域總次數比 merge-base 的 baseline 多：",
				...increases.map(
					(i) => `  ${JSON.stringify(i.literal)}（${i.from} → ${i.to}）`,
				),
			],
		};
	}
	return { code: 0, lines: ["baseline 沒有比 merge-base 的版本變大。"] };
}

export function serializeBaseline(c: Counts): string {
	return `${JSON.stringify(c, null, "\t")}\n`;
}

export function countTotal(c: Counts): number {
	return Object.values(c).reduce(
		(a, lits) => a + Object.values(lits).reduce((x, y) => x + y, 0),
		0,
	);
}

function walk(root: string, rel: string, out: string[]): void {
	const full = join(root, rel);
	let entries: import("node:fs").Dirent[];
	try {
		entries = readdirSync(full, { withFileTypes: true });
	} catch {
		return;
	}
	for (const e of entries) {
		const r = `${rel}/${e.name}`;
		if (e.isDirectory()) {
			if (e.name === "node_modules" || e.name === ".next") continue;
			walk(root, r, out);
		} else if (SOURCE_EXT.test(e.name) && !isExcluded(r)) out.push(r);
	}
}

export function listSources(root: string): string[] {
	const out: string[] = [];
	for (const r of SCAN_ROOTS) {
		if (SOURCE_EXT.test(r)) {
			if (existsSync(join(root, r))) out.push(r);
		} else walk(root, r, out);
	}
	return out.sort(cmp);
}

export function scanRoot(root: string): Counts {
	const sources = new Map<string, string>();
	for (const f of listSources(root))
		sources.set(f, readFileSync(join(root, f), "utf8"));
	return buildCounts(sources);
}

const fmt = (d: Delta): string =>
	`  ${d.file}: ${JSON.stringify(d.literal)}（${d.baseline} → ${d.current}）`;

export interface RunResult {
	code: number;
	lines: string[];
	write?: string;
}

export type Mode = "check" | "update" | "init";

export function run(
	current: Counts,
	baseline: Counts | null,
	mode: Mode,
): RunResult {
	if (mode === "init") {
		if (baseline !== null) {
			return {
				code: 1,
				lines: ["拒絕 --init：baseline 已存在；要收緊請用 --update。"],
			};
		}
		return {
			code: 0,
			lines: [
				`已建立 baseline：${Object.keys(current).length} 個檔、${countTotal(current)} 筆。`,
			],
			write: serializeBaseline(current),
		};
	}
	if (baseline === null) {
		return {
			code: 1,
			lines: [
				`找不到 baseline；第一次建立請執行 \`pnpm exec tsx scripts/check-hardcoded-han.ts --init\`${mode === "update" ? "（--update 不建立 baseline）" : ""}。`,
			],
		};
	}
	if (mode === "update") {
		const { ok, increases } = canUpdate(current, baseline);
		if (!ok) {
			return {
				code: 1,
				lines: [
					"拒絕 --update：某個字面值的全域總次數增加了。",
					...increases.map(
						(i) => `  ${JSON.stringify(i.literal)}（${i.from} → ${i.to}）`,
					),
					"新文字放進 messages（next-intl），不要新增硬寫中文。",
				],
			};
		}
		return {
			code: 0,
			lines: [
				`已更新 baseline：${Object.keys(current).length} 個檔、${countTotal(current)} 筆。`,
			],
			write: serializeBaseline(current),
		};
	}
	const { over, under } = compare(current, baseline);
	if (over.length > 0) {
		return {
			code: 1,
			lines: [
				"新增了 baseline 沒有的硬寫中文（新文字放進 messages，用 next-intl 的 t(…)）：",
				...over.map(fmt),
			],
		};
	}
	if (under.length > 0) {
		return {
			code: 1,
			lines: [
				"硬寫中文減少了，baseline 要收緊（只會變少）。執行 `pnpm exec tsx scripts/check-hardcoded-han.ts --update` 並提交 baseline：",
				...under.map(fmt),
			],
		};
	}
	return {
		code: 0,
		lines: [
			`硬寫中文 ratchet 通過：${Object.keys(current).length} 個檔、${countTotal(current)} 筆。`,
		],
	};
}

const INVENTORY_COLUMNS = [
	"端",
	"檔案:行",
	"函式",
	"欄位",
	"呼叫",
	"句子",
	"來源型態",
	"受眾",
	"去向",
	"判斷理由",
	"所屬步驟",
];

export function parseCsv(text: string): string[][] {
	const rows: string[][] = [];
	let row: string[] = [];
	let cell = "";
	let quoted = false;
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		if (quoted) {
			if (c !== '"') cell += c;
			else if (text[i + 1] === '"') {
				cell += '"';
				i++;
			} else quoted = false;
		} else if (c === '"') quoted = true;
		else if (c === ",") {
			row.push(cell);
			cell = "";
		} else if (c === "\n") {
			row.push(cell);
			rows.push(row);
			row = [];
			cell = "";
		} else if (c !== "\r") cell += c;
	}
	if (cell !== "" || row.length > 0) rows.push([...row, cell]);
	return rows;
}

export function serializeCsv(rows: readonly (readonly string[])[]): string {
	const quote = (s: string): string =>
		/[",\r\n]|^\s/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
	return rows.map((r) => `${r.map(quote).join(",")}\n`).join("");
}

export function errorSourceFiles(repoRoot: string): string[] {
	const out: string[] = [];
	const collect = (base: string, rel: string): void => {
		let entries: import("node:fs").Dirent[];
		try {
			entries = readdirSync(join(repoRoot, base, rel), { withFileTypes: true });
		} catch {
			if (SOURCE_EXT.test(rel) && existsSync(join(repoRoot, base, rel)))
				out.push(`${base}/${rel}`);
			return;
		}
		for (const e of entries) {
			const r = `${rel}/${e.name}`;
			if (e.isDirectory()) {
				if (e.name !== "node_modules" && e.name !== ".next") collect(base, r);
			} else if (SOURCE_EXT.test(e.name) && !isNotProductSource(r))
				out.push(`${base}/${r}`);
		}
	};
	for (const r of SCAN_ROOTS) collect("website", r);
	collect("admin", "src");
	for (const p of readdirSync(join(repoRoot, "packages")))
		collect(`packages/${p}`, "src");
	return out.sort(cmp);
}

export function errorInventory(
	sources: ReadonlyMap<string, string>,
	previous: readonly (readonly string[])[],
	notErrors: readonly (readonly string[])[] = [],
): string[][] {
	const excluded = new Set(notErrors.slice(1).map((r) => `${r[0]}\0${r[1]}`));
	const seen = new Map<string, number>();
	const keyOf = (r: readonly string[]): string => {
		const base = [r[0], r[1]?.split(":")[0], r[2], r[3], r[4], r[5], r[6]].join(
			"\0",
		);
		const n = (seen.get(base) ?? 0) + 1;
		seen.set(base, n);
		return `${base}\0${n}`;
	};
	const judged = new Map<string, readonly string[]>();
	for (const r of previous.slice(1)) {
		if (r[0] === "backend") continue;
		const key = keyOf(r);
		if (r[9]) judged.set(key, r);
	}
	seen.clear();
	const rows: string[][] = [INVENTORY_COLUMNS];
	rows.push(
		...previous
			.slice(1)
			.filter((r) => r[0] === "backend")
			.map((r) => [...r]),
	);
	for (const file of [...sources.keys()].sort(cmp)) {
		const end = file.split("/")[0] ?? "";
		for (const s of collectErrorSentences(file, sources.get(file) ?? "")) {
			if (excluded.has(`${file}\0${s.literal}`)) continue;
			const staff =
				end === "admin" || isDelegatedOnly(file.slice(end.length + 1));
			const audience = staff ? "後台" : "買家賣家";
			const row = [
				end,
				`${file}:${s.line}`,
				s.func,
				"",
				s.context,
				s.literal,
				"直接",
				audience,
				staff ? "staff 句" : "使用者句",
				"",
				"8",
			];
			const old = judged.get(keyOf(row));
			if (old) row.splice(7, 3, old[7] ?? "", old[8] ?? "", old[9] ?? "");
			rows.push(row);
		}
	}
	return rows;
}

const WEBSITE_ROOT = fileURLToPath(new URL("..", import.meta.url));
const BASELINE = join(WEBSITE_ROOT, "scripts/hardcoded-han-baseline.json");

export type Parsed =
	| { mode: Mode }
	| { mode: "against"; path: string }
	| { mode: "errors"; path: string }
	| { error: string };

export function parseArgs(argv: readonly string[]): Parsed {
	const [first, second, ...rest] = argv;
	if (first === undefined) return { mode: "check" };
	if (first === "--check-baseline-against") {
		if (second === undefined || second.startsWith("--") || rest.length > 0)
			return { error: "--check-baseline-against 需要一個路徑且不接其他參數" };
		return { mode: "against", path: second };
	}
	if (first === "--errors") {
		if (second === undefined || second.startsWith("--") || rest.length > 0)
			return { error: "--errors 需要一個路徑且不接其他參數" };
		return { mode: "errors", path: second };
	}
	if (first === "--init" || first === "--update") {
		if (second !== undefined)
			return {
				error:
					second === "--init" || second === "--update"
						? "--init 與 --update 不能同時使用"
						: `未知參數 ${second}`,
			};
		return { mode: first === "--init" ? "init" : "update" };
	}
	return { error: `未知參數 ${first}` };
}

export function main(argv: readonly string[]): number {
	const parsed = parseArgs(argv);
	if ("error" in parsed) {
		console.error(parsed.error);
		return 2;
	}
	if (parsed.mode === "against") {
		if (!existsSync(BASELINE)) {
			console.error("找不到目前的 baseline。");
			return 1;
		}
		const r = runBaselineAgainst(
			JSON.parse(readFileSync(BASELINE, "utf8")) as Counts,
			JSON.parse(readFileSync(parsed.path, "utf8")) as Counts,
		);
		for (const l of r.lines) console[r.code === 0 ? "log" : "error"](l);
		return r.code;
	}
	if (parsed.mode === "errors") {
		const repo = join(WEBSITE_ROOT, "..");
		const sources = new Map<string, string>();
		for (const f of errorSourceFiles(repo))
			sources.set(f, readFileSync(join(repo, f), "utf8"));
		const previous = existsSync(parsed.path)
			? parseCsv(readFileSync(parsed.path, "utf8"))
			: [];
		const excluded = join(parsed.path, "..", "not-errors.csv");
		const rows = errorInventory(
			sources,
			previous,
			existsSync(excluded) ? parseCsv(readFileSync(excluded, "utf8")) : [],
		);
		writeFileSync(parsed.path, serializeCsv(rows));
		console.log(
			`掃了 ${sources.size} 個檔，前端錯誤句 ${rows.filter((r, i) => i > 0 && r[0] !== "backend").length} 句。`,
		);
		return 0;
	}
	const mode = parsed.mode;
	const current = scanRoot(WEBSITE_ROOT);
	const baseline: Counts | null = existsSync(BASELINE)
		? (JSON.parse(readFileSync(BASELINE, "utf8")) as Counts)
		: null;
	const r = run(current, baseline, mode);
	if (r.write !== undefined) writeFileSync(BASELINE, r.write);
	for (const l of r.lines) console[r.code === 0 ? "log" : "error"](l);
	return r.code;
}

if (
	process.argv[1] &&
	relative(process.argv[1], fileURLToPath(import.meta.url)) === ""
) {
	process.exit(main(process.argv.slice(2)));
}
