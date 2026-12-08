import { InvoiceOperationStatus } from "@/lib/codemeta";

export type JobTabValue =
	| "PENDING"
	| "RETRYING"
	| "NEEDS_ATTENTION"
	| "NEEDS_MANUAL"
	| "COMPLETED"
	| "CANCELLED";

export interface JobTab {
	value: JobTabValue;
	label: string;

	statuses: readonly string[];
}

export const JOB_TABS: readonly JobTab[] = [
	{
		value: "PENDING",
		label: "待處理",
		statuses: [
			InvoiceOperationStatus.CREATED,
			InvoiceOperationStatus.AWAITING_TRIGGER,
			InvoiceOperationStatus.READY,
			InvoiceOperationStatus.HELD,
		],
	},
	{
		value: "RETRYING",
		label: "重試中",
		statuses: [
			InvoiceOperationStatus.RETRY_SCHEDULED,
			InvoiceOperationStatus.SENDING,
		],
	},
	{
		value: "NEEDS_ATTENTION",
		label: "需關注",
		statuses: [
			InvoiceOperationStatus.FAILED_PERMANENT,
			InvoiceOperationStatus.FAILED_RETRY_EXHAUSTED,
			InvoiceOperationStatus.SELLER_ACTION_REQUIRED,
		],
	},
	{
		value: "NEEDS_MANUAL",
		label: "需人工",
		statuses: [
			InvoiceOperationStatus.WAITING_CONFIRMATION,
			InvoiceOperationStatus.PROVIDER_STATUS_RECHECK,
			InvoiceOperationStatus.FAILED_UNKNOWN,
			InvoiceOperationStatus.CANCEL_REQUESTED,
			InvoiceOperationStatus.CANCEL_BLOCKED_UNKNOWN,
			InvoiceOperationStatus.CANCELLED_BY_ADMIN,
			InvoiceOperationStatus.MANUAL_PROCESS_ALLOWED,
		],
	},
	{
		value: "COMPLETED",
		label: "已完成",
		statuses: [
			InvoiceOperationStatus.SUCCEEDED,
			InvoiceOperationStatus.RESOLVED_EXTERNALLY,
		],
	},
	{
		value: "CANCELLED",
		label: "已取消／不適用",
		statuses: [
			InvoiceOperationStatus.CANCELLED_BEFORE_ISSUE,
			InvoiceOperationStatus.NOT_APPLICABLE,
		],
	},
];

export const JOB_TAB_VALUES: readonly string[] = JOB_TABS.map((t) => t.value);
