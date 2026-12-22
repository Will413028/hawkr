import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import {
	isDelegatedDisplayCode,
	resolveDelegatedLookup,
} from "../src/features/delegated-operations/governance";

test("② 查詢框兩種識別碼都收：數字跳詳情頁、OPS 代號套成列表篩選", () => {
	assert.deepEqual(
		resolveDelegatedLookup("0196a2b0-0000-7000-8000-000000000001"),
		{
			kind: "session",
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
		},
	);

	assert.deepEqual(resolveDelegatedLookup("OPS-1KXP05J5SRQPS"), {
		kind: "displayCode",
		displayCode: "OPS-1KXP05J5SRQPS",
	});

	assert.deepEqual(resolveDelegatedLookup("  ops-1kxp05j5srqps  "), {
		kind: "displayCode",
		displayCode: "OPS-1KXP05J5SRQPS",
	});

	for (const bad of [
		"",
		"   ",
		"OPS-1KXP05J5SRQ",
		"OPS-1KXP05J5SRQPSX",
		"OPS1KXP05J5SRQPS",
		"O005001417",
		"12345678901234567890",
		"7494008076136087552",
		"0196a2b0-0000-7000-8000-000000000001; DROP TABLE",
	]) {
		assert.deepEqual(
			resolveDelegatedLookup(bad),
			{ kind: "invalid" },
			`「${bad}」不該被當成合法的查詢輸入`,
		);
	}
});

test("代號值域與 gateway／DB CHECK 同一份形狀", () => {
	assert.equal(isDelegatedDisplayCode("OPS-1KXP05J5SRQPS"), true);
	for (const bad of [
		"ops-1kxp05j5srqps",
		"OPS-1KXP05J5SRQP",
		"OPS-1KXP05J5SRQP!",
		"",
		null,
	]) {
		assert.equal(isDelegatedDisplayCode(bad), false);
	}
});

test("入口頁掛的是列表本體，不是一個自己持有查詢狀態的查詢框", async () => {
	const page = await readFile(
		"src/app/admin/delegated-operations/page.tsx",
		"utf8",
	);
	assert.match(page, /<SessionListConsole/u);
	assert.doesNotMatch(
		page,
		/useState/u,
		"入口頁又自己持有查詢狀態 ⇒ 退回只有查詢框的那一版",
	);
	assert.doesNotMatch(page, /<form/u);

	const console_ = await readFile(
		"src/features/delegated-operations/components/SessionListConsole.tsx",
		"utf8",
	);
	assert.match(console_, /resolveDelegatedLookup\(/u);
	assert.doesNotMatch(
		console_.replace(/\/\*[\s\S]*?\*\//gu, ""),
		/OPS-\[0-9A-Z\]/u,
		"元件內自建了第二份代號正則 ⇒ 兩份值域會漂移",
	);
});
