import { InvoiceComplaintStatus } from "@/lib/codemeta/generated";

export type InvoiceComplaintTone = "info" | "warning" | "success" | "neutral";

export interface InvoiceComplaintBanner {
	title: string;
	body: string;
	tone: InvoiceComplaintTone;

	showCountdown: boolean;

	unknown: boolean;
}

const RESOLVED: InvoiceComplaintBanner = {
	title: "申訴已完成",
	body: "文件已補開或補寄，請確認你的電子信箱與上方的文件清單。",
	tone: "success",
	showCountdown: false,
	unknown: false,
};

const PROCESSING: InvoiceComplaintBanner = {
	title: "處理中",
	body: "這件申訴正在處理，有進度會通知你。",
	tone: "info",
	showCountdown: false,
	unknown: false,
};

export function foldInvoiceComplaintStatus(
	status: string,
): InvoiceComplaintBanner {
	switch (status) {
		case InvoiceComplaintStatus.OPEN:
			return {
				title: "已提出申訴",
				body: "我們已通知賣家，賣家需於 3 個工作天內處理。",
				tone: "warning",
				showCountdown: true,
				unknown: false,
			};
		case InvoiceComplaintStatus.OVERDUE:
			return {
				title: "賣家尚未處理",
				body: "已超過處理期限，平台會接手這件案子，有結果會通知你。",
				tone: "warning",
				showCountdown: true,
				unknown: false,
			};
		case InvoiceComplaintStatus.SELLER_RESPONDED:
			return {
				title: "賣家已回覆",
				body: "請查看下方回覆內容；若仍未收到文件，案件會由平台接手。",
				tone: "info",
				showCountdown: true,
				unknown: false,
			};
		case InvoiceComplaintStatus.ESCALATED_TO_ADM:
			return {
				title: "平台處理中",
				body: "案件已交由平台客服處理，有結果會通知你。",
				tone: "info",
				showCountdown: false,
				unknown: false,
			};
		case InvoiceComplaintStatus.RESOLVED:
		case InvoiceComplaintStatus.VIOLATION_CONFIRMED:
			return RESOLVED;
		case InvoiceComplaintStatus.WITHDRAWN:
			return {
				title: "申訴已撤回",
				body: "如仍未收到文件，可再次提出申訴。",
				tone: "neutral",
				showCountdown: false,
				unknown: false,
			};
		default:
			return { ...PROCESSING, unknown: true };
	}
}

export const COMPLAINT_REOPEN_LIMIT = 2;

export interface InvoiceComplaintActions {
	canReject: boolean;

	canWithdraw: boolean;

	showReopen: boolean;

	canReopen: boolean;

	reopenExhausted: boolean;
}

export function complaintActions(
	status: string,
	reopenCount: string,
	reopenAllowedAfter: string,
	nowMs: number,
): InvoiceComplaintActions {
	const resolved = status === InvoiceComplaintStatus.RESOLVED;
	const hasReopenEdge = resolved && reopenAllowedAfter !== "";
	const parsedCount = reopenCount === "" ? 0 : Number(reopenCount);
	const count = Number.isFinite(parsedCount) ? parsedCount : 0;
	const exhausted = count >= COMPLAINT_REOPEN_LIMIT;
	const allowedAtMs =
		reopenAllowedAfter === "" ? Number.NaN : Date.parse(reopenAllowedAfter);
	const cooledDown = Number.isFinite(allowedAtMs) && nowMs >= allowedAtMs;
	return {
		canReject: status === InvoiceComplaintStatus.SELLER_RESPONDED,
		canWithdraw:
			status === InvoiceComplaintStatus.OPEN ||
			status === InvoiceComplaintStatus.OVERDUE ||
			status === InvoiceComplaintStatus.SELLER_RESPONDED,
		showReopen: hasReopenEdge,
		canReopen: hasReopenEdge && !exhausted && cooledDown,
		reopenExhausted: exhausted,
	};
}

export interface ComplaintActionFieldRule {
	hasField: boolean;

	required: boolean;
}

export function complaintActionFieldRule(
	kind: "reject" | "withdraw" | "reopen",
): ComplaintActionFieldRule {
	switch (kind) {
		case "reject":
			return { hasField: true, required: true };
		case "reopen":
			return { hasField: true, required: false };
		default:
			return { hasField: false, required: false };
	}
}

export type ComplaintActionErrorKind =
	| "notFound"
	| "versionConflict"
	| "backendMessage"
	| "idempotencyMismatch"
	| "generic";

export function complaintActionErrorKind(
	code: number,
): ComplaintActionErrorKind {
	switch (code) {
		case 9309:
			return "notFound";
		case 9322:
			return "versionConflict";
		case 9336:
			return "backendMessage";
		case 9350:
			return "idempotencyMismatch";
		default:
			return "generic";
	}
}
