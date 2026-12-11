import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import {
	auditConfirmationText,
	delegationScopeDelta,
	sessionDurationText,
	sessionEndText,
} from "../src/features/delegated-operations/format";
import {
	DELEGATED_AUDIT_ACTION_POST_FREEZE_LABELS,
	delegatedAuditResourceDisplay,
} from "../src/features/delegated-operations/labels";

test("有名稱時顯示名稱", () => {
	assert.equal(
		delegatedAuditResourceDisplay({
			resourceName: "嘉義布袋鮮蚵",
			resourceId: "10015",
		}),
		"嘉義布袋鮮蚵",
	);
});

test("名稱為空但有 ID 時退到 ID，而不是「—」", () => {
	assert.equal(
		delegatedAuditResourceDisplay({ resourceName: "", resourceId: "10015" }),
		"#10015",
	);
});

test("兩者都沒有才是「—」", () => {
	assert.equal(
		delegatedAuditResourceDisplay({ resourceName: "", resourceId: "" }),
		"—",
	);
});

test("列表與稽核內容對話框共用同一支顯示函式，不各自寫 fallback", async () => {
	for (const file of [
		"src/features/delegated-operations/components/SessionAuditConsole.tsx",
		"src/features/delegated-operations/components/AuditDetailDialog.tsx",
	]) {
		const source = await readFile(file, "utf8");
		assert.match(source, /delegatedAuditResourceDisplay\(entry\)/u, file);
		assert.doesNotMatch(source, /entry\.resourceName\s*\|\|/u, file);
	}
});

test("零筆紀錄不得宣稱「均已確認」——那是對空集合的全稱宣稱", () => {
	assert.equal(
		auditConfirmationText({ operationCount: 0, pendingAuditCount: 0 }, 0),
		"本次沒有任何操作紀錄",
	);
});

test("失敗筆數還沒回來且成功/未確認皆為 0 時說「正在確認」，不得當成零筆", () => {
	assert.equal(
		auditConfirmationText({ operationCount: 0, pendingAuditCount: 0 }, null),
		"正在確認稽核紀錄",
	);
});

test("有紀錄且都已確認才說「所有結果均已確認」（成功或失敗任一非零皆算有紀錄）", () => {
	assert.equal(
		auditConfirmationText({ operationCount: 3, pendingAuditCount: 0 }, 0),
		"所有結果均已確認",
	);
	assert.equal(
		auditConfirmationText({ operationCount: 0, pendingAuditCount: 0 }, 2),
		"所有結果均已確認",
	);
	assert.equal(
		auditConfirmationText({ operationCount: 3, pendingAuditCount: 0 }, null),
		"所有結果均已確認",
	);
});

test("有未確認一律優先報幾筆，不被「有紀錄」蓋掉", () => {
	assert.equal(
		auditConfirmationText({ operationCount: 5, pendingAuditCount: 2 }, 1),
		"2 筆結果未確認",
	);
});

test("稽核狀態的任何文案都不含「寫入」，避免與變更摘要欄的「未寫入」撞語意", () => {
	const cases: Array<
		[{ operationCount: number; pendingAuditCount: number }, number | null]
	> = [
		[{ operationCount: 0, pendingAuditCount: 0 }, 0],
		[{ operationCount: 0, pendingAuditCount: 0 }, null],
		[{ operationCount: 3, pendingAuditCount: 0 }, 0],
		[{ operationCount: 0, pendingAuditCount: 0 }, 2],
		[{ operationCount: 5, pendingAuditCount: 2 }, 1],
	];
	for (const [counts, failedCount] of cases) {
		const text = auditConfirmationText(counts, failedCount);
		assert.doesNotMatch(
			text,
			/寫入/u,
			`${JSON.stringify(counts)} / failed=${failedCount} → 「${text}」含「寫入」`,
		);
	}
});

test("表格「變更摘要」欄的 FAILED 文案仍是「未寫入」（衝突只由稽核狀態那一側讓開）", async () => {
	const source = await readFile(
		"src/features/delegated-operations/components/SessionAuditConsole.tsx",
		"utf8",
	);
	assert.match(source, /case "FAILED":\s*\n\s*return "未寫入";/u);
});

test("已撤銷／已到期但沒有 endedAt 時，不得宣稱「尚未結束」", () => {
	assert.equal(sessionEndText(null, "revoked"), "已撤銷（未記錄時刻）");
	assert.equal(sessionEndText(null, "expired"), "已結束（未記錄時刻）");
});

test("真的還在進行時才說「尚未結束」；有 endedAt 一律顯示時刻", () => {
	assert.equal(sessionEndText(null, "active"), "尚未結束");
	assert.notEqual(
		sessionEndText("2026-08-16T12:14:53Z", "revoked"),
		"尚未結束",
	);
	assert.notEqual(
		sessionEndText("2026-08-16T12:14:53Z", "revoked"),
		"已撤銷（未記錄時刻）",
	);
});

test("已撤銷但沒有 endedAt 時，工作時長不得印出一個以「現在」為右端的秒數", () => {
	assert.equal(
		sessionDurationText(48, null, "revoked"),
		"未知（撤銷未記錄結束時刻）",
	);
});

test("右端釘得住的三種情形照印秒數，不因為守門而漏掉真的量得到的時長", () => {
	assert.equal(
		sessionDurationText(48, "2026-08-16T12:22:45Z", "revoked"),
		"48 秒",
	);
	assert.equal(sessionDurationText(900, null, "expired"), "15 分 0 秒");
	assert.equal(sessionDurationText(48, null, "active"), "48 秒");
});

test("同一組輸入下，兩列不得一列說時刻沒記、另一列照報一個量過的秒數", () => {
	const end = sessionEndText(null, "revoked");
	const duration = sessionDurationText(48, null, "revoked");
	assert.match(end, /未記錄時刻/u);
	assert.doesNotMatch(
		duration,
		/\d+\s*秒/u,
		`結束時間說「${end}」，工作時長卻說「${duration}」—— 同一張卡自己打自己`,
	);
});

test("摘要卡的工作時長走 sessionDurationText，且三個參數都傳", async () => {
	const source = await readFile(
		"src/features/delegated-operations/components/SessionAuditConsole.tsx",
		"utf8",
	);
	const code = source
		.replace(/\{\s*\/\*[\s\S]*?\*\/\s*\}/gu, "")
		.replace(/\/\*[\s\S]*?\*\//gu, "")
		.replace(/^[ \t]*\/\/.*$/gmu, "");
	assert.match(
		code,
		/sessionDurationText\(\s*report\.durationSeconds,\s*report\.endedAt,\s*report\.status,?\s*\)/u,
		"工作時長沒有同時吃進 endedAt 與 status ⇒ 它無從得知右端是不是 now",
	);
	assert.doesNotMatch(code, /function formatDuration\b/u);
});

test("範圍差異：新增／移除／同時增減／未變／首次開通各自算得出來", () => {
	assert.deepEqual(
		delegationScopeDelta(
			["products.read"],
			["products.read", "products.write"],
		),
		{ added: ["products.write"], removed: [] },
	);
	assert.deepEqual(
		delegationScopeDelta(
			["products.read", "products.write"],
			["products.read"],
		),
		{ added: [], removed: ["products.write"] },
	);
	assert.deepEqual(
		delegationScopeDelta(
			["products.read", "posts.read"],
			["products.read", "orders.read"],
		),
		{ added: ["orders.read"], removed: ["posts.read"] },
	);
	assert.deepEqual(delegationScopeDelta(["products.read"], ["products.read"]), {
		added: [],
		removed: [],
	});
	assert.deepEqual(
		delegationScopeDelta([], ["products.read", "products.write"]),
		{ added: ["products.read", "products.write"], removed: [] },
	);
	assert.deepEqual(delegationScopeDelta(["products.read"], []), {
		added: [],
		removed: ["products.read"],
	});
});

test("順序沿用來源陣列，不另行排序", () => {
	assert.deepEqual(
		delegationScopeDelta([], ["posts.publish", "products.read", "orders.read"])
			.added,
		["posts.publish", "products.read", "orders.read"],
	);
});

test("歷程表的範圍欄走差異呈現，且完整清單有地方可看", async () => {
	const source = await readFile(
		"src/features/delegated-operations/components/MerchantDelegationAuthorizationPanel.tsx",
		"utf8",
	);
	const code = source
		.replace(/\{\s*\/\*[\s\S]*?\*\/\s*\}/gu, "")
		.replace(/\/\*[\s\S]*?\*\//gu, "")
		.replace(/^[ \t]*\/\/.*$/gmu, "");
	assert.match(code, /delegationScopeDelta\(before, after\)/u);
	assert.match(code, /<ScopeChangeCell/u);
	assert.doesNotMatch(
		code,
		/capabilitiesBefore\s*\n?\s*\.map\(delegationCapabilityLabel\)/u,
		"範圍欄又把 before 完整清單直接印進儲存格",
	);
	assert.match(code, /查看完整範圍/u);
	assert.match(code, /aria-expanded=\{expanded\}/u);
	assert.match(code, /範圍未變更/u);
});

test("理由欄有自己的下限與換行規則，且兩張表都掛上了", async () => {
	const [css, console_, panel] = await Promise.all([
		readFile("src/styles/pages/DelegatedOperations.css", "utf8"),
		readFile(
			"src/features/delegated-operations/components/SessionAuditConsole.tsx",
			"utf8",
		),
		readFile(
			"src/features/delegated-operations/components/MerchantDelegationAuthorizationPanel.tsx",
			"utf8",
		),
	]);
	const rule = /\.adm-audit-table td\.adm-audit-col-reason \{[^}]*\}/u.exec(
		css,
	);
	assert.ok(
		rule,
		"沒有 `.adm-audit-table td.adm-audit-col-reason` ⇒ 特異性贏不了 td:last-child 的 nowrap",
	);
	assert.match(rule[0], /min-width: var\(--adm-audit-reason-min\)/u);
	assert.match(rule[0], /white-space: normal/u);
	const declarations = [
		...css.matchAll(/--adm-audit-reason-min:\s*(\d+)px;/gu),
	];
	assert.equal(
		declarations.length,
		1,
		`--adm-audit-reason-min 宣告了 ${declarations.length} 次，應為 1（.adm-audit-table-wrap）`,
	);
	assert.match(
		/\.adm-audit-table-wrap \{[^}]*\}/u.exec(css)?.[0] ?? "",
		/--adm-audit-reason-min:/u,
		"變數沒宣告在 .adm-audit-table-wrap ⇒ 獨立使用該 wrap 的授權歷程表拿不到它",
	);
	for (const [name, source] of [
		["SessionAuditConsole", console_],
		["MerchantDelegationAuthorizationPanel", panel],
	] as const) {
		assert.equal(
			(source.match(/adm-audit-col-reason/gu) ?? []).length,
			2,
			`${name} 的 .adm-audit-col-reason 應恰出現 2 次（一個 <th> ＋ 一個 <td>）`,
		);
		assert.match(
			source,
			/<th[^>]*className="adm-audit-col-reason"/u,
			`${name} 的 <th> 沒掛 .adm-audit-col-reason ⇒ 表頭與內容欄寬各自為政`,
		);
	}
});

test("商品刪除、庫存調整、庫存設定、存為草稿各自顯示對應的中文標籤", () => {
	const expected: Record<string, string> = {
		PRODUCT_DELETE: "刪除商品",
		PRODUCT_STOCK_ADJUST: "調整商品庫存",
		PRODUCT_STOCK_SET: "設定商品庫存",
		PRODUCT_DRAFT: "商品存為草稿",
	};
	for (const [action, label] of Object.entries(expected)) {
		assert.equal(DELEGATED_AUDIT_ACTION_POST_FREEZE_LABELS[action], label);
	}
});
