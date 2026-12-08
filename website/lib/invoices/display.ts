import { InvoiceDocumentKind } from "@/lib/codemeta/generated";
import { taipeiParts } from "@/lib/date/taipei";

export function formatInvoiceAmount(raw: string): string {
	if (raw === "") return "";
	const parsed = Number(raw);
	if (!Number.isFinite(parsed)) return raw;
	return `NT$ ${parsed.toLocaleString("en-US")}`;
}

export function formatFileSize(bytes: string): string {
	const parsed = Number(bytes);
	if (!Number.isFinite(parsed) || parsed <= 0) return "";
	if (parsed < 1024) return `${parsed} B`;
	if (parsed < 1024 * 1024) return `${Math.round(parsed / 1024)} KB`;
	return `${(parsed / (1024 * 1024)).toFixed(1)} MB`;
}

export function taipeiDaysUntil(
	deadlineAt: string,
	now: number = Date.now(),
): number | null {
	const deadline = taipeiParts(deadlineAt);
	const today = taipeiParts(now);
	if (!deadline || !today) return null;
	const deadlineDay = Date.UTC(deadline.year, deadline.month - 1, deadline.day);
	const todayDay = Date.UTC(today.year, today.month - 1, today.day);
	return Math.round((deadlineDay - todayDay) / 86_400_000);
}

const BUSINESS_TAX_ID = /^[0-9]{8}$/;

export function hasRecipientTaxId(
	documentKind: string,
	recipientTaxId: string,
): boolean {
	return (
		documentKind === InvoiceDocumentKind.B2B &&
		BUSINESS_TAX_ID.test(recipientTaxId)
	);
}
