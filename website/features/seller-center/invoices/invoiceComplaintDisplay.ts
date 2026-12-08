import type { ChipColor } from "@/components/ui/Chip";
import {
	INVOICE_COMPLAINT_STATUS_LABEL,
	InvoiceComplaintStatus,
} from "@/lib/codemeta/enums";

export interface InvoiceComplaintDisplay {
	label: string;
	color: ChipColor;

	unknown: boolean;
}

const COLOR_BY_STATUS: Record<string, ChipColor> = {
	[InvoiceComplaintStatus.OPEN]: "warning",
	[InvoiceComplaintStatus.OVERDUE]: "danger",
	[InvoiceComplaintStatus.SELLER_RESPONDED]: "primary",
	[InvoiceComplaintStatus.ESCALATED_TO_ADM]: "primary",
	[InvoiceComplaintStatus.RESOLVED]: "success",
	[InvoiceComplaintStatus.VIOLATION_CONFIRMED]: "danger",
	[InvoiceComplaintStatus.WITHDRAWN]: "default",
};

export function invoiceComplaintDisplay(
	status: string,
): InvoiceComplaintDisplay {
	const color = COLOR_BY_STATUS[status];
	if (!color) {
		return { label: status || "—", color: "default", unknown: true };
	}
	return {
		label: INVOICE_COMPLAINT_STATUS_LABEL[status] ?? status,
		color,
		unknown: false,
	};
}

export const SELLER_COMPLAINT_VIEWS = [
	{ value: "AWAITING_SELLER", label: "待處理" },
	{ value: "SELLER_RESPONDED", label: "已回覆" },
	{ value: "CLOSED", label: "已結案" },
] as const;

export type SellerComplaintView =
	(typeof SELLER_COMPLAINT_VIEWS)[number]["value"];

export const DEFAULT_SELLER_COMPLAINT_VIEW: SellerComplaintView =
	"AWAITING_SELLER";

export function normalizeSellerComplaintView(raw: string): SellerComplaintView {
	const hit = SELLER_COMPLAINT_VIEWS.find((view) => view.value === raw);
	return hit ? hit.value : DEFAULT_SELLER_COMPLAINT_VIEW;
}

export function isComplaintOverdue(
	status: string,
	remainingBusinessDays: string,
): boolean {
	if (status === InvoiceComplaintStatus.OVERDUE) return true;
	if (remainingBusinessDays === "") return false;
	const remaining = Number(remainingBusinessDays);
	return Number.isFinite(remaining) && remaining < 0;
}

export function isComplaintClosed(status: string): boolean {
	return (
		status === InvoiceComplaintStatus.RESOLVED ||
		status === InvoiceComplaintStatus.VIOLATION_CONFIRMED ||
		status === InvoiceComplaintStatus.WITHDRAWN
	);
}
