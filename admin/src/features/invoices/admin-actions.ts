import {
	SELLER_TAX_REVIEW_DECISION_LABEL,
	SellerTaxReviewDecision,
	SellerTaxReviewStatus,
} from "@/lib/codemeta";

export const TAX_REVIEW_ENDPOINT = "/api/v1/admin/invoices/tax_reviews";

export const JOBS_ENDPOINT = "/api/v1/admin/invoices/jobs";

export const COMPLAINTS_ENDPOINT = "/api/v1/admin/invoices/complaints";

export const DOCUMENTS_ENDPOINT = "/api/v1/admin/invoices/documents";

export function createInvoiceAdminIdempotencyKey(): string {
	const uuid =
		typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
			? crypto.randomUUID()
			: `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 12)}`;
	return `inv-adm-${uuid}`;
}

export const MAX_ADMIN_REASON_RUNES = 500;

export const MAX_ADMIN_NOTE_RUNES = 500;

export const MAX_UNLOCK_EVIDENCE_RUNES = 1000;

export const TAX_DECISION_ALLOWED_FROM: Record<string, readonly string[]> = {
	[SellerTaxReviewDecision.APPROVE_INVOICE_REQUIRED]: [
		SellerTaxReviewStatus.UNDER_REVIEW,
		SellerTaxReviewStatus.SELF_ISSUE_PENDING,
	],
	[SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT]: [
		SellerTaxReviewStatus.UNDER_REVIEW,
		SellerTaxReviewStatus.SELF_ISSUE_PENDING,
	],
	[SellerTaxReviewDecision.REJECT]: [
		SellerTaxReviewStatus.UNDER_REVIEW,
		SellerTaxReviewStatus.SELF_ISSUE_PENDING,
	],
	[SellerTaxReviewDecision.REQUEST_SUPPLEMENT]: [
		SellerTaxReviewStatus.UNDER_REVIEW,
	],
	[SellerTaxReviewDecision.KEEP_UNDER_REVIEW]: [
		SellerTaxReviewStatus.UNDER_REVIEW,
	],
	[SellerTaxReviewDecision.REVOKE]: [
		SellerTaxReviewStatus.APPROVED_INVOICE_REQUIRED,
		SellerTaxReviewStatus.APPROVED_INVOICE_EXEMPT,
	],
	[SellerTaxReviewDecision.REOPEN_REVIEW]: [
		SellerTaxReviewStatus.APPROVED_INVOICE_REQUIRED,
		SellerTaxReviewStatus.APPROVED_INVOICE_EXEMPT,
		SellerTaxReviewStatus.REVOKED,
		SellerTaxReviewStatus.EXPIRED,
	],
};

export const TAX_DECISION_ORDER: readonly string[] = [
	SellerTaxReviewDecision.APPROVE_INVOICE_REQUIRED,
	SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT,
	SellerTaxReviewDecision.REQUEST_SUPPLEMENT,
	SellerTaxReviewDecision.KEEP_UNDER_REVIEW,
	SellerTaxReviewDecision.REJECT,
	SellerTaxReviewDecision.REVOKE,
	SellerTaxReviewDecision.REOPEN_REVIEW,
];

export const TAX_DECISION_NEEDS_CONFIRM: ReadonlySet<string> = new Set([
	SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT,
	SellerTaxReviewDecision.REVOKE,
]);

export const TAX_DECISION_APPROVALS: ReadonlySet<string> = new Set([
	SellerTaxReviewDecision.APPROVE_INVOICE_REQUIRED,
	SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT,
]);

export function taxDecisionAvailable(
	decision: string,
	reviewStatus: string,
): boolean {
	return (TAX_DECISION_ALLOWED_FROM[decision] ?? []).includes(reviewStatus);
}

export const RECEIPT_AUTH_SIGNABLE_STATUSES: readonly string[] = [
	SellerTaxReviewStatus.SUBMITTED,
	SellerTaxReviewStatus.UNDER_REVIEW,
	SellerTaxReviewStatus.SUPPLEMENT_REQUIRED,
	SellerTaxReviewStatus.SELF_ISSUE_PENDING,
	SellerTaxReviewStatus.APPROVED_INVOICE_EXEMPT,
];

export function receiptAuthRelevant(reviewStatus: string): boolean {
	return RECEIPT_AUTH_SIGNABLE_STATUSES.includes(reviewStatus);
}

export function taxDecisionBlockedByReceiptAuth(
	decision: string,
	receiptAuthorized: boolean,
): boolean {
	return (
		decision === SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT &&
		!receiptAuthorized
	);
}

export function taxDecisionLabel(decision: string): string {
	return SELLER_TAX_REVIEW_DECISION_LABEL[decision] ?? decision;
}

export const TAX_DECISION_CONSEQUENCE: Record<string, string> = {
	[SellerTaxReviewDecision.APPROVE_INVOICE_REQUIRED]:
		"核定之後這個賣家的訂單會開立統一發票，核定效期預設一年。",
	[SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT]:
		"核定免用統一發票之後，這個賣家的訂單改由平台代製收據，買家在結帳頁看到的法定告知也會跟著改變。",
	[SellerTaxReviewDecision.REQUEST_SUPPLEMENT]:
		"退回給賣家補件，理由會出現在賣家端；補齊後會自動回到審核中。",
	[SellerTaxReviewDecision.KEEP_UNDER_REVIEW]:
		"狀態不變、期限不動，只留下一筆審核備註。",
	[SellerTaxReviewDecision.REJECT]: "駁回之後這個賣家 7 天內不能重新申請。",
	[SellerTaxReviewDecision.REVOKE]:
		"撤銷已核定的資格。已經代製的收據不追溯，但會留下分界時點；之後的訂單依撤銷後的狀態處理。",
	[SellerTaxReviewDecision.REOPEN_REVIEW]:
		"重新把這筆申請放回審核中，可用於受理逾期補件或發起複審。",
};

export const TAX_EXTENSION_APPROVE = "APPROVE";
export const TAX_EXTENSION_REJECT = "REJECT";

export const TAX_EXTENSION_DEFAULT_DAYS = 30;

export const TAX_EXTENSION_MAX_DAYS = 365;

export function taxExtensionApprovable(
	reviewStatus: string,
	extensionCount: string,
): boolean {
	return (
		reviewStatus === SellerTaxReviewStatus.SELF_ISSUE_PENDING &&
		(extensionCount === "" || extensionCount === "0")
	);
}

export const FUNDING_DECISION_SELLER = "SELLER_FUNDED";
export const FUNDING_DECISION_PLATFORM = "PLATFORM_FUNDED";

export const FUNDING_DECISION_OPTIONS: ReadonlyArray<{
	value: string;
	label: string;
	hint: string;
}> = [
	{
		value: FUNDING_DECISION_SELLER,
		label: "由賣家吸收",
		hint: "折扣視為賣家給的折讓，開立金額為折扣後金額。",
	},
	{
		value: FUNDING_DECISION_PLATFORM,
		label: "由平台吸收",
		hint: "折扣視為平台補貼，開立金額為折扣前金額。",
	},
];

export const EXTERNAL_INVOICE_NO_PATTERN = /^[A-Z]{2}[0-9]{8}$/u;

export const MANUAL_UNLOCK_AWAITING = "AWAITING_SECOND_APPROVAL";
export const MANUAL_UNLOCK_APPROVED = "APPROVED";
export const MANUAL_UNLOCK_REJECTED = "REJECTED";
export const MANUAL_UNLOCK_EXPIRED = "EXPIRED";

export const MANUAL_UNLOCK_STATUS_LABEL: Record<string, string> = {
	[MANUAL_UNLOCK_AWAITING]: "等待第二位管理員覆核",
	[MANUAL_UNLOCK_APPROVED]: "已覆核放行",
	[MANUAL_UNLOCK_REJECTED]: "已駁回",
	[MANUAL_UNLOCK_EXPIRED]: "已逾期失效（發起後 24 小時）",
};

export const COMPLAINT_ACTION_REMIND_SELLER = "REMIND_SELLER";
export const COMPLAINT_ACTION_REQUEST_REWORK = "REQUEST_REWORK";
export const COMPLAINT_ACTION_DECIDE_RESOLVED = "DECIDE_RESOLVED";
export const COMPLAINT_ACTION_DECIDE_VIOLATION = "DECIDE_VIOLATION";
export const COMPLAINT_ACTION_RECOMMEND_SUSPENSION = "RECOMMEND_SUSPENSION";

export const COMPLAINT_ACTION_ALLOWED_FROM: Record<string, readonly string[]> =
	{
		[COMPLAINT_ACTION_REMIND_SELLER]: [
			"OPEN",
			"OVERDUE",
			"SELLER_RESPONDED",
			"ESCALATED_TO_ADM",
		],
		[COMPLAINT_ACTION_REQUEST_REWORK]: ["ESCALATED_TO_ADM"],
		[COMPLAINT_ACTION_DECIDE_RESOLVED]: ["ESCALATED_TO_ADM"],
		[COMPLAINT_ACTION_DECIDE_VIOLATION]: ["ESCALATED_TO_ADM"],
		[COMPLAINT_ACTION_RECOMMEND_SUSPENSION]: ["VIOLATION_CONFIRMED"],
	};

export const COMPLAINT_ACTION_ORDER: readonly string[] = [
	COMPLAINT_ACTION_REMIND_SELLER,
	COMPLAINT_ACTION_REQUEST_REWORK,
	COMPLAINT_ACTION_DECIDE_RESOLVED,
	COMPLAINT_ACTION_DECIDE_VIOLATION,
	COMPLAINT_ACTION_RECOMMEND_SUSPENSION,
];

export const COMPLAINT_ACTION_LABEL: Record<string, string> = {
	[COMPLAINT_ACTION_REMIND_SELLER]: "提醒賣家",
	[COMPLAINT_ACTION_REQUEST_REWORK]: "要求再次處理",
	[COMPLAINT_ACTION_DECIDE_RESOLVED]: "判定已解決",
	[COMPLAINT_ACTION_DECIDE_VIOLATION]: "判定賣家違規",
	[COMPLAINT_ACTION_RECOMMEND_SUSPENSION]: "建議暫停接單",
};

export const COMPLAINT_ACTION_CONSEQUENCE: Record<string, string> = {
	[COMPLAINT_ACTION_REMIND_SELLER]: "案件狀態不變，只留下一筆往來紀錄與稽核。",
	[COMPLAINT_ACTION_REQUEST_REWORK]:
		"案件退回賣家並重新計算處理期限，狀態回到「處理中」。",
	[COMPLAINT_ACTION_DECIDE_RESOLVED]:
		"判定沒有違規並結案。買家在 24 小時後仍可重開這件申訴。",
	[COMPLAINT_ACTION_DECIDE_VIOLATION]:
		"判定賣家違規並結案（終態，不可重開）。回應會帶回 90 天內的違規件數與是否達到停權門檻——但發票模組不執行處分，處分要另外建立措施。",
	[COMPLAINT_ACTION_RECOMMEND_SUSPENSION]:
		"只產生一份停權建議與稽核紀錄，案件狀態不變。**它不會停權任何人**：實際處分要另外建立措施。",
};

export const COMPLAINT_ACTION_NEEDS_CONFIRM: ReadonlySet<string> = new Set([
	COMPLAINT_ACTION_RECOMMEND_SUSPENSION,
]);

export const COMPLAINT_ACTION_DANGER: ReadonlySet<string> = new Set([
	COMPLAINT_ACTION_DECIDE_VIOLATION,
	COMPLAINT_ACTION_RECOMMEND_SUSPENSION,
]);

export function complaintActionAvailable(
	action: string,
	status: string,
): boolean {
	return (COMPLAINT_ACTION_ALLOWED_FROM[action] ?? []).includes(status);
}

export const ACTION_CONFLICT_CODES: ReadonlySet<number> = new Set([
	9321, 9322, 9323, 9336, 9341, 9343, 9345, 9348, 9349,
]);

export const TAX_APPROVAL_IDENTITY_INCOMPLETE_CODE = 9353;

export const TAX_APPROVAL_RECEIPT_AUTH_MISSING_CODE = 9354;

export const DOCUMENT_RESUME_NOT_ALLOWED_CODE = 9341;

export const TAX_PROFILE_NOT_FOUND_CODE = 9320;
export const COMPLAINT_NOT_FOUND_CODE = 9309;
export const JOB_NOT_FOUND_CODE = 9340;
export const DOCUMENT_NOT_FOUND_CODE = 9301;

export const MANUAL_UNLOCK_NEEDS_SECOND_APPROVAL_CODE = 9344;

export const RESEND_TOO_FREQUENT_CODE = 9352;
export const RESEND_WINDOW_MINUTES = 10;

export function actionConflictText(code: number): string {
	if (code === 9345) {
		return "覆核的人不能是發起的人，也不能是當初提出取消的人。請由另一位管理員覆核。";
	}
	if (code === 9323) {
		return "這筆申請的延長次數已經用完（只能延長一次），畫面已更新。";
	}
	if (code === 9341) {
		return "這件工作目前不能安全重試——後端無法確認服務商端沒有產生文件。畫面已更新。";
	}
	if (code === 9349) {
		return "這件工作尚未開放回報賣家自行開立的結果（需要先完成人工出口解鎖）。畫面已更新。";
	}
	return "這筆資料剛剛有新的變更，或目前的狀態無法進行這個動作，畫面已更新。";
}
