import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import type { DateLike } from "../lib/date/taipei";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));

const SCAN_ROOTS = ["app", "components", "features", "lib"];

const INTENTIONAL_DEVICE_TIMEZONE: readonly string[] = [];

const DATE_OPTION_KEYS = [
	"year",
	"month",
	"day",
	"hour",
	"minute",
	"second",
	"weekday",
	"era",
	"timeZone",
	"timeZoneName",
	"hour12",
	"hourCycle",
	"dateStyle",
	"timeStyle",
	"dayPeriod",
	"fractionalSecondDigits",
	"calendar",
];

function stripCommentsAndStringBodies(src: string): string {
	type Frame = { kind: "template" } | { kind: "expr"; depth: number };
	const stack: Frame[] = [];
	let out = "";
	let i = 0;
	const n = src.length;

	while (i < n) {
		const top = stack.length > 0 ? stack[stack.length - 1] : undefined;
		const c = src[i];
		const next = src[i + 1];

		if (top?.kind === "template") {
			if (c === "\\") {
				i += 2;
				continue;
			}
			if (c === "`") {
				stack.pop();
				out += "`";
				i += 1;
				continue;
			}
			if (c === "$" && next === "{") {
				stack.push({ kind: "expr", depth: 0 });
				out += "${";
				i += 2;
				continue;
			}
			if (c === "\n") out += "\n";
			i += 1;
			continue;
		}

		if (c === "/" && next === "/") {
			while (i < n && src[i] !== "\n") {
				out += " ";
				i += 1;
			}
			continue;
		}

		if (c === "/" && next === "*") {
			out += "  ";
			i += 2;
			while (i < n && !(src[i] === "*" && src[i + 1] === "/")) {
				out += src[i] === "\n" ? "\n" : " ";
				i += 1;
			}
			out += "  ";
			i += 2;
			continue;
		}

		if (c === '"' || c === "'") {
			out += c;
			i += 1;
			while (i < n && src[i] !== c) {
				if (src[i] === "\\") {
					i += 2;
					continue;
				}
				if (src[i] === "\n") out += "\n";
				i += 1;
			}
			out += c;
			i += 1;
			continue;
		}

		if (c === "`") {
			stack.push({ kind: "template" });
			out += "`";
			i += 1;
			continue;
		}

		if (top?.kind === "expr") {
			if (c === "{") {
				top.depth += 1;
			} else if (c === "}") {
				if (top.depth === 0) {
					stack.pop();
					out += "}";
					i += 1;
					continue;
				}
				top.depth -= 1;
			}
		}

		out += c;
		i += 1;
	}

	return out;
}

function argumentText(code: string, openParen: number): string {
	let depth = 0;
	for (let i = openParen; i < code.length; i += 1) {
		if (code[i] === "(") depth += 1;
		else if (code[i] === ")") {
			depth -= 1;
			if (depth === 0) return code.slice(openParen + 1, i);
		}
	}
	return code.slice(openParen + 1);
}

function receiverToken(code: string, dotIndex: number): string {
	let end = dotIndex;
	while (end > 0 && /\s/.test(code[end - 1])) end -= 1;

	if (code[end - 1] === ")") {
		let depth = 0;
		let i = end - 1;
		for (; i >= 0; i -= 1) {
			if (code[i] === ")") depth += 1;
			else if (code[i] === "(") {
				depth -= 1;
				if (depth === 0) break;
			}
		}
		end = i;
		while (end > 0 && /\s/.test(code[end - 1])) end -= 1;
	}

	const prefix = code.slice(Math.max(0, end - 64), end);
	const match = prefix.match(/([A-Za-z_$][\w$]*)$/);
	return match ? match[1] : "";
}

function looksLikeDateReceiver(token: string): boolean {
	if (!token) return false;
	if (token === "Date") return true;
	if (
		/^(d|dt|date|datetime|time|ts|instant|created|updated|deadline)$/i.test(
			token,
		)
	) {
		return true;
	}
	return /(At|Date|Time|Deadline)$/.test(token);
}

const LOCAL_TIME_MEMBERS = [
	"getFullYear",
	"getMonth",
	"getDate",
	"getHours",
	"getMinutes",
	"getSeconds",
	"getDay",
	"setHours",
	"setMinutes",
	"setSeconds",
	"setDate",
	"setMonth",
	"setFullYear",
];

interface LocalTimeBudget {
	count: number;

	reason: string;
}

const LOCAL_TIME_ALLOWLIST: Record<string, LocalTimeBudget> = {
	"components/ui/CalendarMonth.tsx": {
		count: 42,
		reason:
			"日曆元件操作的是**民曆日期**（使用者在格子上點的那一天），不是 instant。" +
			"強制台北會讓國外使用者點到的日期位移一天，本地時區在這裡才是正確語意。" +
			"33 → 42：補上 APG grid 的方向鍵導覽（addDays / addMonthsKeepingDay 兩個" +
			"日期位移 helper），走的是同一組民曆語意。",
	},
	"components/ui/DatePicker.tsx": {
		count: 11,
		reason:
			"同 CalendarMonth：輸入元件產出的是 `YYYY-MM-DD` 民曆字串（證照有效期、生日），" +
			"不是時間點。",
	},
	"features/account/screens/messages/ThreadClient.tsx": {
		count: 13,
		reason:
			"聊天日期分隔線的分組鍵（dayKey）與「今天/昨天」判定。「今天」是個人時區語意" +
			"還是商家時區語意需要業務裁決，且 dayKey 與標籤必須同進退，不能只改一半。待裁決。",
	},
	"features/account/screens/overview/AccountOverviewClient.tsx": {
		count: 2,
		reason:
			"「本年度」期間篩選的起點。改成台北年初會位移 ≤8h，改變跨年前後訂單落在哪一年。待裁決。",
	},
	"features/seller-center/messages/SellerMessagesWorkspaceClient.tsx": {
		count: 6,
		reason:
			"賣家分析的今天/昨天/7d/30d 區間邊界（dayStart/dayEnd/resolveRange）。" +
			"改邊界會改變統計筆數。待裁決。",
	},
};

interface Violation {
	file: string;
	line: number;
	api: string;
	snippet: string;
}

function listSourceFiles(dir: string, acc: string[]): string[] {
	for (const entry of readdirSync(dir, { withFileTypes: true })) {
		const full = path.join(dir, entry.name);
		if (entry.isDirectory()) {
			if (entry.name === "__tests__" || entry.name === "node_modules") continue;
			listSourceFiles(full, acc);
			continue;
		}
		if (
			/\.(ts|tsx)$/.test(entry.name) &&
			!/\.(unit|browser)\.test\.tsx?$/.test(entry.name)
		) {
			acc.push(full);
		}
	}
	return acc;
}

function countLocalTimeUsages(code: string): number {
	let total = 0;

	for (const member of LOCAL_TIME_MEMBERS) {
		const needle = `.${member}(`;
		let from = 0;
		for (;;) {
			const hit = code.indexOf(needle, from);
			if (hit === -1) break;
			from = hit + needle.length;
			total += 1;
		}
	}

	let from = 0;
	for (;;) {
		const hit = code.indexOf("new Date(", from);
		if (hit === -1) break;
		const openParen = hit + "new Date(".length - 1;
		from = openParen + 1;
		const args = argumentText(code, openParen);
		let depth = 0;
		let topLevelComma = false;
		for (let k = 0; k < args.length; k += 1) {
			const ch = args[k];
			if (ch === "(" || ch === "[" || ch === "{") depth += 1;
			else if (ch === ")" || ch === "]" || ch === "}") depth -= 1;
			else if (ch === "," && depth === 0 && args.slice(k + 1).trim() !== "") {
				topLevelComma = true;
			}
		}
		if (topLevelComma) total += 1;
	}

	return total;
}

function scan(): Violation[] {
	const violations: Violation[] = [];

	for (const root of SCAN_ROOTS) {
		for (const file of listSourceFiles(path.join(repoRoot, root), [])) {
			const rel = path.relative(repoRoot, file);
			const code = stripCommentsAndStringBodies(readFileSync(file, "utf8"));

			for (const api of [
				"toLocaleDateString",
				"toLocaleTimeString",
				"toLocaleString",
			]) {
				const needle = `.${api}(`;
				let from = 0;
				for (;;) {
					const hit = code.indexOf(needle, from);
					if (hit === -1) break;
					from = hit + needle.length;

					const openParen = hit + needle.length - 1;
					const args = argumentText(code, openParen);
					const receiver = receiverToken(code, hit);

					const isDateUsage =
						api !== "toLocaleString" ||
						looksLikeDateReceiver(receiver) ||
						DATE_OPTION_KEYS.some((key) =>
							new RegExp(`(^|[{,\\s])${key}\\s*:`).test(args),
						);
					if (!isDateUsage) continue;

					const line = code.slice(0, hit).split("\n").length;
					const marker = `${rel}:${receiver}`;
					if (INTENTIONAL_DEVICE_TIMEZONE.includes(marker)) continue;

					violations.push({
						file: rel,
						line,
						api,
						snippet: `${receiver}.${api}(${args.trim().slice(0, 60)})`,
					});
				}
			}
		}
	}

	return violations;
}

test("日期／時間格式化不得裸用 toLocale*，一律走 lib/date/taipei", () => {
	const violations = scan();
	assert.deepEqual(
		violations.map((v) => `${v.file}:${v.line} — ${v.snippet}`),
		[],
		"這些呼叫點的輸出會跟著 runtime 時區／ICU 版本飄（#374 的 root cause）。\n" +
			"改用 @/lib/date/taipei 的 formatTaipeiDate / formatTaipeiDateTime /\n" +
			"formatTaipeiMonthDayTime / formatTaipeiMonthDay；需要新的呈現格式就在該檔\n" +
			"加一個具名輸出，不要在呼叫點自己組 Intl。真的需要使用者裝置本地時區，\n" +
			"把 `檔案:receiver` 加進本檔的 INTENTIONAL_DEVICE_TIMEZONE 並在程式碼寫明理由。",
	);
});

test("local-time getter 只准出現在帳本登記的位置，數量必須完全相符", () => {
	const actual: Record<string, number> = {};

	for (const root of SCAN_ROOTS) {
		for (const file of listSourceFiles(path.join(repoRoot, root), [])) {
			const rel = path.relative(repoRoot, file);
			if (rel === "lib/date/taipei.ts") continue;
			const code = stripCommentsAndStringBodies(readFileSync(file, "utf8"));
			const count = countLocalTimeUsages(code);
			if (count > 0) actual[rel] = count;
		}
	}

	const expected = Object.fromEntries(
		Object.entries(LOCAL_TIME_ALLOWLIST).map(([file, { count }]) => [
			file,
			count,
		]),
	);

	assert.deepEqual(
		actual,
		expected,
		"本地時區呼叫點的帳本對不上（tests/date-formatting-taipei.test.ts 的 LOCAL_TIME_ALLOWLIST）。\n" +
			"多出來的檔案／數字 = 有人新增了以瀏覽器時區運作的日期程式碼：\n" +
			"  · 如果它會**渲染成畫面文字** → 改用 @/lib/date/taipei 的 formatter\n" +
			"    （排版湊不出來就用 taipeiParts()，不要回頭碰 getFullYear 家族）\n" +
			"  · 如果它是**篩選／比較／民曆輸入**，本地時區才是對的 → 在帳本加一筆並寫明理由\n" +
			"少掉的數字 = 有人修好了一處：把 count 調降，順手更新 reason。",
	);
});

test("共用 helper 自己不得依賴 runtime 時區（只准用 getUTC*）", () => {
	const src = readFileSync(path.join(repoRoot, "lib/date/taipei.ts"), "utf8");
	const code = stripCommentsAndStringBodies(src);

	for (const getter of [
		"getFullYear",
		"getMonth",
		"getDate",
		"getHours",
		"getMinutes",
		"getDay",
		"setHours",
	]) {
		assert.ok(
			!code.includes(`.${getter}(`),
			`lib/date/taipei.ts 不得使用 local-time getter \`${getter}\`（改用 getUTC* + 固定 +08:00 位移）`,
		);
	}

	assert.ok(
		!code.includes("toLocale") && !code.includes("Intl."),
		"lib/date/taipei.ts 必須自己組字串：Intl / toLocale* 的輸出受 runtime ICU 版本影響，是第二條 mismatch 途徑",
	);
});

test("helper 提供的具名輸出涵蓋全站四種日期呈現", () => {
	const src = readFileSync(path.join(repoRoot, "lib/date/taipei.ts"), "utf8");
	for (const fn of [
		"formatTaipeiDate",
		"formatTaipeiDateTime",
		"formatTaipeiMonthDayTime",
		"formatTaipeiMonthDay",
	]) {
		assert.match(
			src,
			new RegExp(`export function ${fn}\\b`),
			`lib/date/taipei.ts 應輸出 ${fn}（呼叫點改用它取代裸 toLocale*）`,
		);
	}
});

const TZ_MATRIX = [
	"Asia/Taipei",
	"Asia/Tokyo",
	"Pacific/Kiritimati",
	"UTC",
	"America/Los_Angeles",
	"Pacific/Niue",
];

const TZ_INVARIANT_INPUTS: readonly DateLike[] = [
	"2026/07/19",
	"2026/01/01",
	"2026-07-19",
	"2026-07-19 08:30",
	"2026-07-19T08:30:00",
	"2026-07-19T08:30:00Z",
	"2026-07-19T08:30:00+08:00",
	1785000000000,
	1785000000,
	"1785000000000",
];

test("所有 formatter 的輸出與 runtime 時區脫鉤（含無時區標記的牆上時間字串）", async () => {
	const originalTz = process.env.TZ;
	const mod = await import("../lib/date/taipei");
	const formatters = [
		"formatTaipeiDate",
		"formatTaipeiDateTime",
		"formatTaipeiMonthDayTime",
		"formatTaipeiMonthDay",
		"formatTaipeiShortDate",
		"formatTaipeiTime",
	] as const;

	try {
		for (const input of TZ_INVARIANT_INPUTS) {
			for (const name of formatters) {
				const outputs = TZ_MATRIX.map((tz) => {
					process.env.TZ = tz;
					return `${tz}=${(mod[name] as (v: DateLike) => string)(input)}`;
				});
				const distinct = new Set(outputs.map((o) => o.split("=")[1]));
				assert.equal(
					distinct.size,
					1,
					`${name}(${JSON.stringify(input)}) 的輸出跟著 runtime 時區跑：\n  ` +
						`${outputs.join("\n  ")}\n` +
						"無時區標記的字串一律是台北牆上時間，必須走 toEpochMs 的 WALL_CLOCK_RE\n" +
						"分支（Date.UTC - 08:00），不能落到 Date.parse（它以本地時區解讀）。",
				);
			}
		}
	} finally {
		if (originalTz === undefined) delete process.env.TZ;
		else process.env.TZ = originalTz;
	}
});

test("牆上時間字串以台北時區還原，且不存在的日期不會靜默進位", async () => {
	const originalTz = process.env.TZ;
	const { toEpochMs, formatTaipeiDateTime } = await import(
		"../lib/date/taipei"
	);
	try {
		process.env.TZ = "Asia/Tokyo";

		assert.equal(toEpochMs("2026/07/19"), Date.UTC(2026, 6, 18, 16, 0, 0));
		assert.equal(toEpochMs("2026-07-19"), Date.UTC(2026, 6, 18, 16, 0, 0));
		assert.equal(
			formatTaipeiDateTime("2026-07-19T08:30:00"),
			"2026/07/19 08:30",
		);

		for (const bogus of [
			"2026-02-30",
			"2026-13-01",
			"2026/00/10",
			"2026-07-19T08:99",
			"2026-07-19T24:00:00",
			"2026-07-19T08:30:99",
		]) {
			assert.equal(toEpochMs(bogus), null, `${bogus} 應無法解讀`);
		}
	} finally {
		if (originalTz === undefined) delete process.env.TZ;
		else process.env.TZ = originalTz;
	}
});
