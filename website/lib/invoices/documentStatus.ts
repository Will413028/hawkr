import {
	INVOICE_DOCUMENT_STATUS_LABEL,
	InvoiceDocumentStatus,
} from "@/lib/codemeta/generated";

export type InvoiceDocumentTone = "default" | "success" | "warning" | "danger";

export interface InvoiceDocumentStatusDisplay {
	label: string;
	tone: InvoiceDocumentTone;

	unknown: boolean;
}

const PROCESSING_LABEL = "處理中";

const PROCESSING: InvoiceDocumentStatusDisplay = {
	label: PROCESSING_LABEL,
	tone: "default",
	unknown: false,
};

function labelOf(status: string): string {
	return INVOICE_DOCUMENT_STATUS_LABEL[status] ?? PROCESSING_LABEL;
}

export function canResendInvoiceNotification(status: string): boolean {
	switch (status) {
		case InvoiceDocumentStatus.ISSUED:
		case InvoiceDocumentStatus.RESOLVED_EXTERNALLY:
		case InvoiceDocumentStatus.VOIDED:
			return true;
		default:
			return false;
	}
}

export function foldInvoiceDocumentStatus(
	status: string,
): InvoiceDocumentStatusDisplay {
	switch (status) {
		case InvoiceDocumentStatus.PENDING:
		case InvoiceDocumentStatus.ISSUING:
		case InvoiceDocumentStatus.ISSUE_FAILED:
		case InvoiceDocumentStatus.AWAITING_MANUAL:
		case InvoiceDocumentStatus.VOIDING:
			return PROCESSING;
		case InvoiceDocumentStatus.ISSUED:
			return {
				label: labelOf(InvoiceDocumentStatus.ISSUED),
				tone: "success",
				unknown: false,
			};
		case InvoiceDocumentStatus.SUPERSEDED:
		case InvoiceDocumentStatus.VOIDED:
			return {
				label: labelOf(InvoiceDocumentStatus.VOIDED),
				tone: "warning",
				unknown: false,
			};
		case InvoiceDocumentStatus.CANCELLED_BEFORE_ISSUE:
			return {
				label: labelOf(InvoiceDocumentStatus.CANCELLED_BEFORE_ISSUE),
				tone: "default",
				unknown: false,
			};
		case InvoiceDocumentStatus.NOT_APPLICABLE:
			return {
				label: labelOf(InvoiceDocumentStatus.NOT_APPLICABLE),
				tone: "default",
				unknown: false,
			};
		case InvoiceDocumentStatus.RESOLVED_EXTERNALLY:
			return {
				label: labelOf(InvoiceDocumentStatus.RESOLVED_EXTERNALLY),
				tone: "warning",
				unknown: false,
			};
		default:
			return { ...PROCESSING, unknown: true };
	}
}
