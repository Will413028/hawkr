import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const ROOT = join(import.meta.dirname, "..", "..", "..");
const read = (p: string) => readFileSync(join(ROOT, p), "utf8");

const DETAIL = "features/seller-center/invoices/SellerInvoiceDetailPage.tsx";
const CARD = "features/seller-center/invoices/SellerOrderInvoiceCard.tsx";
const DOCUMENTS =
	"features/seller-center/invoices/documents/SellerInvoiceDocumentsPage.tsx";

describe("賣家面複用共用判準（backend#3084 / fileUnavailableReason）", () => {
	it("載具列必須用 carrierRowKindOf 判別，不得只看 carrierSummary", () => {
		const src = read(DETAIL);
		expect(src).toContain("SellerInvoiceDetailPage");
		expect(src).toContain("carrierRowKindOf(summary.carrierSummary");
	});

	it("fileUnavailableReason 兩處都要翻譯，不得直出代碼", () => {
		for (const p of [DETAIL, CARD]) {
			const src = read(p);
			expect(src).toContain("invoiceFileUnavailableHint");
			expect(src).not.toMatch(
				/\{\s*detail\.summary\.fileUnavailableReason\s*\}/,
			);
			expect(src).not.toMatch(/\{\s*reason\s*\}/);
		}
	});
});

describe("賣家發票列表的契約欄位", () => {
	it("不讀取已從 invoice 契約移除的出貨狀態", () => {
		const src = read(DOCUMENTS);
		const legacyField = ["shipment", "Status"].join("");
		expect(src).not.toContain(legacyField);
	});
});
