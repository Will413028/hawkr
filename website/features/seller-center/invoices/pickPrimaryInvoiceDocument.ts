import type { SellerInvoiceDocumentItem } from "@/lib/invoices/seller-types";

export function pickPrimaryInvoiceDocument(
	items: readonly SellerInvoiceDocumentItem[],
): SellerInvoiceDocumentItem | null {
	if (items.length === 0) return null;
	const rank = (x: SellerInvoiceDocumentItem) =>
		x.summary.status === "SUPERSEDED" ? 0 : 1;
	const at = (x: SellerInvoiceDocumentItem) =>
		x.summary.issuedAt || x.updatedAt || "";
	return items.reduce((best, cur) => {
		if (rank(cur) !== rank(best)) return rank(cur) > rank(best) ? cur : best;
		return at(cur) > at(best) ? cur : best;
	}, items[0]);
}
