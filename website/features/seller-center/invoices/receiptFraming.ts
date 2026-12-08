const DOCUMENT_KIND_RECEIPT = "RECEIPT";

export function isReceiptKind(
	documentKind: string | undefined | null,
): boolean {
	return documentKind === DOCUMENT_KIND_RECEIPT;
}

export function docNoun(documentKind: string | undefined | null): string {
	return isReceiptKind(documentKind) ? "收據" : "發票";
}

export function invoiceSectionLabel(
	documentKind: string | undefined | null,
): string {
	return `${docNoun(documentKind)}與稅籍`;
}

export function isReceiptOnlySeller(
	overview: { taxReviewStatus: string; invoiceMode: string } | null,
): boolean {
	if (!overview) return false;
	return (
		overview.taxReviewStatus === "APPROVED_INVOICE_EXEMPT" ||
		overview.invoiceMode === "PLATFORM_RECEIPT"
	);
}

export function framedNavItem<T extends { href: string; label: string }>(
	item: T,
	receiptOnly: boolean,
): T {
	if (!receiptOnly || item.href !== "/seller-center/invoices") return item;
	return { ...item, label: "收據與稅籍" };
}

export function documentsPageLabel(receiptOnly: boolean): string {
	return receiptOnly ? "收據紀錄" : "發票與收據紀錄";
}
