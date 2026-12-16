import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

test("③ 載入中／篩選無結果／真的沒有紀錄，三句話互不相同", async () => {
	const src = await readFile(
		"src/features/delegated-operations/components/AllAuditLogConsole.tsx",
		"utf8",
	);
	const loading = "正在載入代行紀錄…";
	const filtered = "目前的篩選條件沒有符合的代行紀錄。";
	const truly = "平台上還沒有任何代行操作紀錄。";
	for (const s of [loading, filtered, truly]) {
		assert.ok(src.includes(s), `缺少空狀態文案：${s}`);
	}
	assert.equal(new Set([loading, filtered, truly]).size, 3);
	assert.match(src, /auditQuery\.isError/u);
	assert.match(src, /role="alert"/u);
});

test("④ 有人按得到：零 caller ＝ 未交付", async () => {
	const entry = await readFile(
		"src/features/delegated-operations/components/SessionListConsole.tsx",
		"utf8",
	);
	assert.match(entry, /href="\/admin\/delegated-operations\/audit-logs"/u);

	const page = await readFile(
		"src/app/admin/delegated-operations/audit-logs/page.tsx",
		"utf8",
	);
	assert.match(page, /<AllAuditLogConsole/u);
});
