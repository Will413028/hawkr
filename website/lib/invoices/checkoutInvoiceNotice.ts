import type { InvoiceDocumentSummary } from "./types";

export function checkoutPaidInvoiceNotice(invoiceMode: string): string {
	switch (invoiceMode) {
		case "AMEGO_AUTO":
			return "付款完成，系統正在處理發票";
		case "PLATFORM_RECEIPT":
			return "付款完成，收據將顯示在訂單詳情";
		case "SELLER_SELF_ISSUE":
		case "LEGACY_MANUAL":
			return "付款完成，賣家將依訂單資訊自行開立發票";
		default:
			return "付款完成，系統正在處理發票";
	}
}

export function checkoutInvoiceCarrier(
	documents: InvoiceDocumentSummary[],
): string {
	for (let i = documents.length - 1; i >= 0; i -= 1) {
		const summary = documents[i]?.carrierSummary ?? "";
		if (summary !== "") return summary;
	}
	return "";
}
