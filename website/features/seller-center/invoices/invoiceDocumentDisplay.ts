import type { ChipColor } from "@/components/ui/Chip";
import {
	INVOICE_DOCUMENT_STATUS_LABEL,
	InvoiceDocumentStatus,
} from "@/lib/codemeta/enums";

export interface InvoiceDocumentDisplay {
	label: string;
	color: ChipColor;

	unknown: boolean;
}

const COLOR_BY_STATUS: Record<string, ChipColor> = {
	[InvoiceDocumentStatus.ISSUED]: "success",
	[InvoiceDocumentStatus.RESOLVED_EXTERNALLY]: "success",
	[InvoiceDocumentStatus.PENDING]: "warning",
	[InvoiceDocumentStatus.ISSUING]: "warning",
	[InvoiceDocumentStatus.VOIDING]: "warning",
	[InvoiceDocumentStatus.ISSUE_FAILED]: "danger",
	[InvoiceDocumentStatus.AWAITING_MANUAL]: "danger",
	[InvoiceDocumentStatus.VOIDED]: "default",
	[InvoiceDocumentStatus.SUPERSEDED]: "default",
	[InvoiceDocumentStatus.NOT_APPLICABLE]: "default",
	[InvoiceDocumentStatus.CANCELLED_BEFORE_ISSUE]: "default",
};

export function invoiceDocumentDisplay(status: string): InvoiceDocumentDisplay {
	const color = COLOR_BY_STATUS[status];
	if (!color) {
		return { label: status || "—", color: "default", unknown: true };
	}
	return {
		label: INVOICE_DOCUMENT_STATUS_LABEL[status] ?? status,
		color,
		unknown: false,
	};
}

export function isInvoiceDocumentAbnormal(status: string): boolean {
	return (
		status === InvoiceDocumentStatus.ISSUE_FAILED ||
		status === InvoiceDocumentStatus.AWAITING_MANUAL
	);
}

export function isInvoiceDocumentProcessing(status: string): boolean {
	return (
		status === InvoiceDocumentStatus.PENDING ||
		status === InvoiceDocumentStatus.ISSUING ||
		status === InvoiceDocumentStatus.VOIDING
	);
}
