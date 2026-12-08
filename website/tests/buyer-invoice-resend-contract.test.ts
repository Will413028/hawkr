import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { InvoiceDocumentStatus } from "@/lib/codemeta/enums";
import { canResendInvoiceNotification } from "@/lib/invoices/documentStatus";

const root = fileURLToPath(new URL("..", import.meta.url));
const read = (relativePath: string) =>
	readFileSync(path.join(root, relativePath), "utf8");
const stripComments = (source: string) =>
	source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "");

const B05 = "features/invoices/screens/InvoiceDocumentDetailClient.tsx";
const BUYER_REPO = "lib/invoices/buyer-repo.ts";

test("B05 渲染重寄通知入口，且閘門是可重寄狀態表", () => {
	const source = stripComments(read(B05));

	assert.ok(
		/<ResendNotificationCard\b/.test(source),
		"B05 定義了重寄卡卻沒有渲染它 ⇒ 買家沒有重寄入口，只能去開一張申訴",
	);
	assert.ok(
		/canResendInvoiceNotification\(summary\.status\)\s*\?\s*\(?\s*<ResendNotificationCard/.test(
			source,
		),
		"B05 的重寄入口沒有以 canResendInvoiceNotification 當閘門（見檔頭失效方式 ②）",
	);
	assert.ok(
		source.includes("useResendInvoiceNotification"),
		"B05 沒有接上端點 71 的 mutation hook",
	);
});

test("端點 71 的呼叫在 repo 層，且帶得出冪等鍵", () => {
	const repo = stripComments(read(BUYER_REPO));
	assert.ok(
		repo.includes("export async function resendBuyerInvoiceNotification"),
		"buyer-repo 沒有匯出 resendBuyerInvoiceNotification",
	);
	assert.ok(
		/resendBuyerInvoiceNotification\([\s\S]{0,400}?idempotent\(idempotencyKey\)/.test(
			repo,
		),
		"端點 71 沒有帶 Idempotency-Key",
	);
	assert.ok(repo.includes("notification_resends"), "端點 71 的路徑不見了");
});

test("可重寄的狀態集合與 invoice-service 的 resendableStatus 一致", () => {
	const allowed = new Set([
		InvoiceDocumentStatus.ISSUED,
		InvoiceDocumentStatus.RESOLVED_EXTERNALLY,
		InvoiceDocumentStatus.VOIDED,
	]);
	for (const status of Object.values(InvoiceDocumentStatus)) {
		assert.equal(
			canResendInvoiceNotification(status),
			allowed.has(status),
			`狀態 ${status} 的可重寄判定與後端 resendableStatus 不一致`,
		);
	}
});
