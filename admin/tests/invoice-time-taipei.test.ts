import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";
import { formatDateTime, formatTaipeiDateTime } from "../src/lib/format";

const CASES: Array<[string, string]> = [
	["2026-08-29T19:56:50Z", "2026/08/30 03:56:50"],
	["2026-08-29T20:56:50Z", "2026/08/30 04:56:50"],
	["2026-09-02T16:37:21Z", "2026/09/03 00:37:21"],
];

test("台北換算逐值正確（三個值取自 #3053 的實測表）", () => {
	for (const [iso, want] of CASES) {
		assert.equal(formatDateTime(iso), want, `${iso} 的台北時間應為 ${want}`);
	}
});

test("輸出與 runtime 時區脫鉤：改 process.env.TZ 不影響結果", () => {
	const original = process.env.TZ;
	try {
		for (const tz of ["Asia/Tokyo", "Asia/Taipei", "UTC", "America/New_York"]) {
			process.env.TZ = tz;
			assert.equal(
				formatDateTime("2026-08-29T19:56:50Z"),
				"2026/08/30 03:56:50",
				`TZ=${tz} 下輸出改變了 ⇒ 又跟著 runtime 時區跑了`,
			);
		}
	} finally {
		process.env.TZ = original;
	}
});

test("跨日邊界：UTC 當天 16:00 之後在台北已是隔天", () => {
	assert.equal(formatDateTime("2026-08-29T15:59:59Z"), "2026/08/29 23:59:59");
	assert.equal(formatDateTime("2026-08-29T16:00:00Z"), "2026/08/30 00:00:00");
});

test("空值與壞值：空回破折號、解析不出來回原字串（不得吞成空白）", () => {
	assert.equal(formatDateTime(null), "—");
	assert.equal(formatDateTime(""), "—");
	assert.equal(formatDateTime("not-a-date"), "not-a-date");
	assert.equal(formatTaipeiDateTime(null), "—", "空值不該被加上時區後綴");
});

test("formatTaipeiDateTime 只是加後綴，值與 formatDateTime 一致", () => {
	assert.equal(
		formatTaipeiDateTime("2026-08-29T19:56:50Z"),
		"2026/08/30 03:56:50 (台北)",
	);
});

const TZ_RATCHET_EXEMPT = new Set(["src/app/admin/page.tsx"]);

test("ADM 不得自己組時間字串（一律走 lib/format 的台北釘死版）", async () => {
	const roots = ["src/app", "src/features", "src/components", "src/lib"];
	const offenders: string[] = [];
	const banned =
		/\.(toLocaleString|toLocaleDateString|toLocaleTimeString|getFullYear|getMonth|getDate|getHours|getMinutes|getSeconds)\s*\(/;

	const walk = async (dir: string): Promise<void> => {
		for (const entry of await readdir(dir, { withFileTypes: true })) {
			const full = path.join(dir, entry.name);
			if (entry.isDirectory()) {
				await walk(full);
				continue;
			}
			if (!/\.tsx?$/.test(entry.name)) continue;
			if (TZ_RATCHET_EXEMPT.has(full)) continue;
			if (full === "src/lib/format.ts") continue;
			const src = await readFile(full, "utf8");
			for (const [i, line] of src.split("\n").entries()) {
				if (/toLocaleString\(\s*\)/.test(line)) continue;
				if (line.trimStart().startsWith("*")) continue;
				if (banned.test(line))
					offenders.push(`${full}:${i + 1} ${line.trim()}`);
			}
		}
	};

	for (const root of roots) await walk(root);
	assert.deepEqual(
		offenders,
		[],
		`這些位置自己組時間字串，會跟著看的人的瀏覽器時區跑：\n${offenders.join("\n")}\n` +
			`修法：改用 @/lib/format 的 formatDateTime／formatDateTimeShort／formatDate／` +
			`formatDateLabel／formatWeekday。真的要顯示「看的人的本機時刻」才登記進 TZ_RATCHET_EXEMPT。`,
	);
});
