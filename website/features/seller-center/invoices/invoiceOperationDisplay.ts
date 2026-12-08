import type { ChipColor } from "@/components/ui/Chip";
import {
	INVOICE_OPERATION_STATUS_LABEL,
	InvoiceOperationStatus,
} from "@/lib/codemeta/enums";

export interface InvoiceOperationDisplay {
	label: string;
	color: ChipColor;

	unknown: boolean;
}

const COLOR_BY_STATUS: Record<string, ChipColor> = {
	[InvoiceOperationStatus.SUCCEEDED]: "success",
	[InvoiceOperationStatus.RESOLVED_EXTERNALLY]: "success",
	[InvoiceOperationStatus.CREATED]: "default",
	[InvoiceOperationStatus.AWAITING_TRIGGER]: "default",
	[InvoiceOperationStatus.READY]: "default",
	[InvoiceOperationStatus.SENDING]: "warning",
	[InvoiceOperationStatus.RETRY_SCHEDULED]: "warning",
	[InvoiceOperationStatus.WAITING_CONFIRMATION]: "warning",
	[InvoiceOperationStatus.PROVIDER_STATUS_RECHECK]: "warning",
	[InvoiceOperationStatus.HELD]: "warning",
	[InvoiceOperationStatus.CANCEL_REQUESTED]: "warning",
	[InvoiceOperationStatus.FAILED_PERMANENT]: "danger",
	[InvoiceOperationStatus.FAILED_RETRY_EXHAUSTED]: "danger",
	[InvoiceOperationStatus.FAILED_UNKNOWN]: "danger",
	[InvoiceOperationStatus.CANCEL_BLOCKED_UNKNOWN]: "danger",
	[InvoiceOperationStatus.SELLER_ACTION_REQUIRED]: "danger",
	[InvoiceOperationStatus.MANUAL_PROCESS_ALLOWED]: "primary",
	[InvoiceOperationStatus.CANCELLED_BY_ADMIN]: "default",
	[InvoiceOperationStatus.NOT_APPLICABLE]: "default",
	[InvoiceOperationStatus.CANCELLED_BEFORE_ISSUE]: "default",
};

export function invoiceOperationDisplay(
	status: string,
): InvoiceOperationDisplay {
	const color = COLOR_BY_STATUS[status];
	if (!color) {
		return { label: status || "—", color: "default", unknown: true };
	}
	return {
		label: INVOICE_OPERATION_STATUS_LABEL[status] ?? status,
		color,
		unknown: false,
	};
}

export function isInvoiceOperationDone(status: string): boolean {
	return status === InvoiceOperationStatus.SUCCEEDED;
}

export function isInvoiceOperationResolvedExternally(status: string): boolean {
	return status === InvoiceOperationStatus.RESOLVED_EXTERNALLY;
}
