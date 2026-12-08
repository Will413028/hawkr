import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const read = (relativePath: string) =>
	readFileSync(path.join(root, relativePath), "utf8");
const stripComments = (source: string) =>
	source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "");

const SITES = [
	"features/invoices/screens/InvoiceDocumentDetailClient.tsx",
	"features/seller-center/invoices/SellerInvoiceDetailPage.tsx",
] as const;

test("兩個渲染點都不得用純真值判斷 recipientTaxId", () => {
	for (const site of SITES) {
		const source = stripComments(read(site));
		assert.ok(
			!/\brecipientTaxId\s*\?/.test(source),
			`${site} 用純真值判斷 recipientTaxId ⇒ B2C 的哨兵值 0000000000 會被印出來（#3012）`,
		);
		assert.ok(
			/hasRecipientTaxId\(/.test(source),
			`${site} 沒有走共用判準 hasRecipientTaxId`,
		);
	}
});

test("判準只有一份，且兩邊都餵 documentKind", () => {
	for (const site of SITES) {
		const source = stripComments(read(site));
		assert.ok(
			/hasRecipientTaxId\(\s*[\s\S]{0,60}?documentKind/.test(source),
			`${site} 呼叫 hasRecipientTaxId 但沒有傳 documentKind`,
		);
		assert.ok(
			!source.includes("0000000000"),
			`${site} 出現硬編碼的哨兵值 ⇒ 判準被複製了一份，哨兵值改變時會分岔`,
		);
	}

	const helper = stripComments(read("lib/invoices/display.ts"));
	assert.ok(
		/export function hasRecipientTaxId/.test(helper),
		"hasRecipientTaxId 不在 lib/invoices/display.ts",
	);
	assert.ok(
		/InvoiceDocumentKind\.B2B/.test(helper),
		"判準沒有錨在 documentKind === B2B（改成字面值比對會在哨兵值改變時靜默失效）",
	);
});
