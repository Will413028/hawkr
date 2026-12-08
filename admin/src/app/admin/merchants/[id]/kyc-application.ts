import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, type Transport } from "@connectrpc/connect";
import { createQueryOptions } from "@connectrpc/connect-query";
import {
	type GetKYCApplicationResponse,
	type KYCApplication,
	type KYCDocument,
	type KYCRegistration,
	type KYCRegistrationCheck,
	KYCRegistrationOutcome,
	KYCRegistrationStatus,
	type KYCReview,
	KYCReviewAction,
	SellerAdminService,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import {
	KYCField,
	type KYCIssue,
	KYCIssueCode,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { formatDate as formatCalendarDate } from "@hawkr/api/proto/date";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { sellerKYCField } from "@hawkr/ui-text/keys";
import { type QueryClient, skipToken } from "@tanstack/react-query";
import type { ActionResult } from "@/lib/connect-action";
import { formatDateTimeShort } from "@/lib/format";
import { staffTextOrUnknown, unknownText } from "@/lib/ui-text";
import { firstVisibleLabel } from "@/lib/unavailability";
import { addressText } from "./store-detail";

export const GCIS_PENDING_TEXT = "登記資料查詢中…";

export const GCIS_OVERDUE_TEXT = "登記資料查詢超過預定時間仍未完成";
export const GCIS_OVERDUE_DETAIL = "請按「重新查詢」重新送出。";
export const GCIS_NONE_TEXT = "沒有登記資料";
export const GCIS_NOT_FOUND_TEXT = "查無此統編";
export const GCIS_UNAVAILABLE_TEXT = "查詢失敗";

export const KYC_CONFLICT_TEXT =
	"申請的內容已經變動（可能別的管理員先處理了，或登記資料有了新的查詢結果）。畫面已重新讀取，你輸入的內容還在，請確認後再送出。";

export const APPROVE_HINT_TEXT =
	"核准後系統會建立收款帳戶，賣家再到金流商完成收款設定";
export const APPROVE_SUCCESS_TEXT = APPROVE_HINT_TEXT;
export const REJECT_SUCCESS_TEXT =
	"已退回申請，賣家可依你指出的問題修改後重新送審。";

export const REQUERY_SUCCESS_TEXT =
	"已排入重新查詢，結果出來後會更新在商業登記欄。";

export type KycApplicationState =
	| { state: "none" }
	| { state: "loading" }
	| { state: "error" }
	| { state: "ready"; application: KYCApplication };

export function kycApplicationOf(
	applicationId: string | undefined,
	result: {
		error: unknown;
		data: { application?: KYCApplication } | undefined;
	},
): KycApplicationState {
	if (!applicationId) return { state: "none" };
	if (result.error != null) {
		return result.error instanceof ConnectError &&
			result.error.code === Code.NotFound
			? { state: "none" }
			: { state: "error" };
	}
	if (result.data === undefined) return { state: "loading" };
	if (!result.data.application) return { state: "error" };
	return { state: "ready", application: result.data.application };
}

export const POLL_MIN_MS = 3000;
export const POLL_MAX_MS = 60_000;

function backoffMs(elapsedMs: number, minMs: number, maxMs: number): number {
	return Math.min(maxMs, Math.max(minMs, Math.floor(elapsedMs / 4)));
}

export function registrationPollInterval(
	pending: KYCRegistrationCheck | undefined,
	now: Date,
): number | false {
	if (!pending) return false;
	if (!pending.requestTime || !pending.deadlineTime) return false;
	const remaining =
		timestampDate(pending.deadlineTime).getTime() - now.getTime();
	if (remaining <= 0) return false;
	const elapsed = Math.max(
		0,
		now.getTime() - timestampDate(pending.requestTime).getTime(),
	);
	return Math.min(
		backoffMs(elapsed, POLL_MIN_MS, POLL_MAX_MS),
		remaining + 1000,
	);
}

export function registrationOverdue(
	pending: KYCRegistrationCheck | undefined,
	now: Date,
): boolean {
	if (!pending) return false;
	if (!pending.deadlineTime) return true;
	return now.getTime() >= timestampDate(pending.deadlineTime).getTime();
}

export interface ReviewActions {
	canApprove: boolean;

	canReject: boolean;

	canRequery: boolean;
}

export function reviewActions(
	application: KYCApplication | undefined,
): ReviewActions {
	const complete =
		application !== undefined &&
		application.id !== "" &&
		application.etag !== "";
	return {
		canApprove: complete && application.canApprove,
		canReject: complete && application.canReject,
		canRequery: application?.canRequeryRegistration === true,
	};
}

export function reviewBlockedLabel(
	application: KYCApplication | undefined,
): string | undefined {
	return application
		? firstVisibleLabel(application.approveUnavailabilities)
		: undefined;
}

function isKnownKycField(field: KYCField): boolean {
	return (
		field !== KYCField.KYC_FIELD_UNSPECIFIED && KYCField[field] !== undefined
	);
}

export function kycFieldLabel(field: KYCField): string {
	return staffTextOrUnknown(sellerKYCField(field));
}

const DOCUMENT_FIELDS: ReadonlySet<KYCField> = new Set([
	KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS,
]);

export function isDocumentField(field: KYCField): boolean {
	return DOCUMENT_FIELDS.has(field);
}

export const KYC_ISSUE_CODE_LABEL: Record<
	Exclude<KYCIssueCode, KYCIssueCode.KYC_ISSUE_CODE_UNSPECIFIED>,
	string
> = {
	[KYCIssueCode.KYC_ISSUE_CODE_UNREADABLE]: "看不清楚",
	[KYCIssueCode.KYC_ISSUE_CODE_MISMATCH]: "與其他資料不一致",
	[KYCIssueCode.KYC_ISSUE_CODE_EXPIRED]: "已過期",
	[KYCIssueCode.KYC_ISSUE_CODE_MISSING]: "缺少",
	[KYCIssueCode.KYC_ISSUE_CODE_INVALID]: "格式或內容不符規定",
	[KYCIssueCode.KYC_ISSUE_CODE_OTHER]: "其他",
};

export const KYC_ISSUE_CODE_OPTIONS: readonly KYCIssueCode[] = [
	KYCIssueCode.KYC_ISSUE_CODE_UNREADABLE,
	KYCIssueCode.KYC_ISSUE_CODE_MISMATCH,
	KYCIssueCode.KYC_ISSUE_CODE_EXPIRED,
	KYCIssueCode.KYC_ISSUE_CODE_MISSING,
	KYCIssueCode.KYC_ISSUE_CODE_INVALID,
	KYCIssueCode.KYC_ISSUE_CODE_OTHER,
];

export function kycIssueCodeLabel(code: KYCIssueCode): string {
	return (
		(KYC_ISSUE_CODE_LABEL as Partial<Record<KYCIssueCode, string>>)[code] ??
		unknownText()
	);
}

export function issueAssetRequired(code: KYCIssueCode): boolean {
	return (
		code === KYCIssueCode.KYC_ISSUE_CODE_UNREADABLE ||
		code === KYCIssueCode.KYC_ISSUE_CODE_EXPIRED ||
		code === KYCIssueCode.KYC_ISSUE_CODE_MISMATCH ||
		code === KYCIssueCode.KYC_ISSUE_CODE_INVALID
	);
}

export function issueAssetForbidden(code: KYCIssueCode): boolean {
	return code === KYCIssueCode.KYC_ISSUE_CODE_MISSING;
}

export const ISSUE_ASSET_REQUIRED_TEXT = "這個原因要指定是哪一張文件";
export const ISSUE_ASSET_FORBIDDEN_TEXT =
	"缺少文件指的是整個位置，不能指定某一張文件。";

export const ISSUE_MESSAGE_MAX = 500;

export const REJECT_TEXT_MAX = 1000;

export interface IssueFieldOption {
	field: KYCField;
	label: string;
	document: boolean;
}

export function issuableFieldOptions(
	application: Pick<KYCApplication, "issuableFields">,
): IssueFieldOption[] {
	return application.issuableFields.filter(isKnownKycField).map((field) => ({
		field,
		label: kycFieldLabel(field),
		document: isDocumentField(field),
	}));
}

export interface DocumentChoice {
	field: KYCField;
	assetId: string;
	label: string;
}

function documentLabel(field: KYCField, position: number): string {
	return `${kycFieldLabel(field)} ${position + 1}`;
}

export function documentChoices(
	application: Pick<KYCApplication, "documents">,
): DocumentChoice[] {
	const out: DocumentChoice[] = [];
	for (const d of application.documents) {
		if (!isDocumentField(d.field) || !d.assetId) continue;
		out.push({
			field: d.field,
			assetId: d.assetId,
			label: documentLabel(d.field, d.position),
		});
	}
	return out;
}

export interface KycIssueDraft {
	key: string;
	field: KYCField;

	documentAssetId: string;

	documentLabel: string;
	code: KYCIssueCode;
	message: string;
}

export interface ReviewDraft {
	issues: readonly KycIssueDraft[];
	rejectReason: string;
	internalNote: string;
}

export const EMPTY_REVIEW_DRAFT: ReviewDraft = {
	issues: [],
	rejectReason: "",
	internalNote: "",
};

export function validateIssueDraft(
	issue: Omit<KycIssueDraft, "key" | "documentLabel">,
	options: readonly IssueFieldOption[],
	choices: readonly DocumentChoice[],
	existing: readonly KycIssueDraft[],
): string | undefined {
	const option = options.find((o) => o.field === issue.field);
	if (!option) return "請選擇有問題的欄位。";
	if (!KYC_ISSUE_CODE_OPTIONS.includes(issue.code)) return "請選擇原因。";
	const message = trimGoSpace(issue.message);
	if (message.length === 0) return "請填寫給賣家看的說明。";
	if (goTrimmedRuneCount(message) > ISSUE_MESSAGE_MAX) {
		return `說明最多 ${ISSUE_MESSAGE_MAX} 字。`;
	}
	if (issue.documentAssetId) {
		if (!option.document) return "這個欄位不是文件，不能指定文件。";
		if (
			!choices.some(
				(c) => c.field === issue.field && c.assetId === issue.documentAssetId,
			)
		) {
			return "找不到指定的文件，請重新選擇。";
		}
	}
	if (option.document) {
		if (issue.documentAssetId && issueAssetForbidden(issue.code)) {
			return ISSUE_ASSET_FORBIDDEN_TEXT;
		}
		if (!issue.documentAssetId && issueAssetRequired(issue.code)) {
			return ISSUE_ASSET_REQUIRED_TEXT;
		}
	}
	if (
		existing.some(
			(e) =>
				e.field === issue.field && e.documentAssetId === issue.documentAssetId,
		)
	) {
		return "這個欄位（文件）已經有一項問題，請先移除或修改它。";
	}
	return undefined;
}

export function validateRejectDraft(draft: ReviewDraft): string | undefined {
	if (draft.issues.length === 0)
		return "請至少指出一項問題，賣家才知道要修改什麼。";
	const reason = trimGoSpace(draft.rejectReason);
	if (reason.length === 0) return "請填寫退回原因，它會回傳給賣家。";
	if (goTrimmedRuneCount(reason) > REJECT_TEXT_MAX) {
		return `退回原因最多 ${REJECT_TEXT_MAX} 字。`;
	}
	if (goTrimmedRuneCount(trimGoSpace(draft.internalNote)) > REJECT_TEXT_MAX) {
		return `內部備註最多 ${REJECT_TEXT_MAX} 字。`;
	}
	return undefined;
}

export function buildRejectRequest(
	application: Pick<KYCApplication, "id" | "etag">,
	draft: ReviewDraft,
) {
	return {
		id: application.id,
		etag: application.etag,
		reason: trimGoSpace(draft.rejectReason),
		issues: draft.issues.map((i) => ({
			field: i.field,
			documentAssetId: i.documentAssetId,
			code: i.code,
			message: trimGoSpace(i.message),
		})),
		internalNote: trimGoSpace(draft.internalNote),
	};
}

export function issueView(issue: {
	field: KYCField;
	code: KYCIssueCode;
	message: string;
	documentLabel?: string;
	hasDocument?: boolean;
}): { field: string; code: string; message: string; document?: string } {
	return {
		field: kycFieldLabel(issue.field),
		code: kycIssueCodeLabel(issue.code),
		message: issue.message,
		document:
			issue.documentLabel ?? (issue.hasDocument ? "指定的文件" : undefined),
	};
}

export function serverIssueView(issue: KYCIssue) {
	return issueView({
		field: issue.field,
		code: issue.code,
		message: issue.message,
		hasDocument: issue.documentAssetId !== "",
	});
}

export function draftAfter(
	draft: ReviewDraft,
	result: ActionResult,
): ReviewDraft {
	return result.ok ? EMPTY_REVIEW_DRAFT : draft;
}

export function reviewActionLabel(action: KYCReviewAction): string {
	switch (action) {
		case KYCReviewAction.KYC_REVIEW_ACTION_SUBMIT:
			return "賣家送出";
		case KYCReviewAction.KYC_REVIEW_ACTION_APPROVE:
			return "核准";
		case KYCReviewAction.KYC_REVIEW_ACTION_REJECT:
			return "退回";
		case KYCReviewAction.KYC_REVIEW_ACTION_CANCEL:
			return "賣家取消";
		default:
			return "-";
	}
}

export function reviewerLabel(review: KYCReview): string {
	return review.reviewerAdminId
		? `管理員 ${review.reviewerAdminId}`
		: review.action === KYCReviewAction.KYC_REVIEW_ACTION_SUBMIT ||
				review.action === KYCReviewAction.KYC_REVIEW_ACTION_CANCEL
			? "賣家"
			: "-";
}

export function lastRejection(
	reviews: readonly KYCReview[],
): KYCReview | undefined {
	for (let i = reviews.length - 1; i >= 0; i--) {
		if (reviews[i].action === KYCReviewAction.KYC_REVIEW_ACTION_REJECT) {
			return reviews[i];
		}
	}
	return undefined;
}

export interface PreviewImage {
	src: string;
	alt: string;
}

const ADMIN_FILES_PREFIX = "/api/files/admin/";

export function documentSrc(viewUri: string): string | undefined {
	if (!viewUri.startsWith(ADMIN_FILES_PREFIX)) return undefined;
	if (viewUri.includes("//") || viewUri.includes("..")) return undefined;
	if (/[\s\\?#]/u.test(viewUri)) return undefined;
	return `/api/bff${viewUri}`;
}

export function documentsOf(
	application: Pick<KYCApplication, "documents">,
	field: KYCField,
): KYCDocument[] {
	return application.documents
		.filter((d) => d.field === field)
		.sort((a, b) => a.position - b.position);
}

export function sellerTypeLabel(application: KYCApplication): string {
	switch (application.subject.case) {
		case "business":
			return "企業賣家";
		case "individual":
			return "個人賣家";
		default:
			return "-";
	}
}

export function dateText(
	date: { year: number; month: number; day: number } | undefined,
): string {
	return formatCalendarDate(date) || "-";
}

export type GcisMark = "mismatch" | "unverifiable";

export interface GcisRow {
	key: string;
	label: string;

	applicant: string;

	registry: string;

	mark?: GcisMark;
}

export type GcisHeaderKind =
	| "pending"
	| "overdue"
	| "none"
	| "found"
	| "notFound"
	| "unavailable";

export interface GcisView {
	header: {
		kind: GcisHeaderKind;
		text: string;

		detail?: string;

		previous?: string;
	};
	rows: GcisRow[];

	warning?: string;
}

function outcomeText(check: KYCRegistrationCheck): string | undefined {
	switch (check.outcome) {
		case KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_FOUND:
			return "查到";
		case KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_NOT_FOUND:
			return GCIS_NOT_FOUND_TEXT;
		case KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_UNAVAILABLE:
			return GCIS_UNAVAILABLE_TEXT;
		default:
			return undefined;
	}
}

function checkSummary(check: KYCRegistrationCheck): string | undefined {
	const result = outcomeText(check);
	if (!result || !check.queryTime) return undefined;
	return `查詢時間 ${formatDateTimeShort(timestampDate(check.queryTime))}・${result}`;
}

export function pendingDeadlineText(
	pending: KYCRegistrationCheck,
): string | undefined {
	if (!pending.deadlineTime) return undefined;
	return `最晚 ${formatDateTimeShort(timestampDate(pending.deadlineTime)).slice(-5)} 會有結果`;
}

function headerOf(application: KYCApplication, now: Date): GcisView["header"] {
	const check = application.registrationCheck;
	const summary = check ? checkSummary(check) : undefined;
	const pending = application.pendingRegistrationCheck;
	if (pending) {
		if (registrationOverdue(pending, now)) {
			return {
				kind: "overdue",
				text: GCIS_OVERDUE_TEXT,
				detail: GCIS_OVERDUE_DETAIL,
				previous: summary,
			};
		}
		return {
			kind: "pending",
			text: GCIS_PENDING_TEXT,
			detail: pendingDeadlineText(pending),
			previous: summary,
		};
	}
	if (!check || !summary) return { kind: "none", text: GCIS_NONE_TEXT };
	switch (check.outcome) {
		case KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_FOUND:
			return { kind: "found", text: summary };
		case KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_NOT_FOUND:
			return { kind: "notFound", text: summary };
		default:
			return { kind: "unavailable", text: summary };
	}
}

function registrationStatusLabel(status: KYCRegistrationStatus): string {
	switch (status) {
		case KYCRegistrationStatus.KYC_REGISTRATION_STATUS_ACTIVE:
			return "核准設立";
		case KYCRegistrationStatus.KYC_REGISTRATION_STATUS_ORDERED_TO_DISSOLVE:
			return "命令解散";
		case KYCRegistrationStatus.KYC_REGISTRATION_STATUS_TERMINATED:
			return "已終止";
		case KYCRegistrationStatus.KYC_REGISTRATION_STATUS_UNKNOWN:
			return "現況不明";
		default:
			return "-";
	}
}

function suspendPeriod(
	registration: KYCRegistration,
): { start: string; end: string } | undefined {
	const start = formatCalendarDate(registration.suspendStartDate);
	const end = formatCalendarDate(registration.suspendEndDate);
	return start || end ? { start, end } : undefined;
}

function periodText(period: { start: string; end: string }): string {
	if (period.start && period.end) return `${period.start} 至 ${period.end}`;
	return period.start ? `${period.start} 起` : `至 ${period.end}`;
}

export function registrationWarning(
	check: KYCRegistrationCheck | undefined,
): string | undefined {
	if (
		check?.outcome !== KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_FOUND ||
		!check.registration
	) {
		return undefined;
	}
	const registration = check.registration;
	if (
		registration.status ===
			KYCRegistrationStatus.KYC_REGISTRATION_STATUS_ACTIVE &&
		!registration.suspendedAtQuery
	) {
		return undefined;
	}
	const period = suspendPeriod(registration);
	const base =
		registration.statusText || registrationStatusLabel(registration.status);
	return period ? `${base}（停業期間 ${periodText(period)}）` : base;
}

function markOf(
	check: KYCRegistrationCheck | undefined,
	field: KYCField,
): GcisMark | undefined {
	if (
		check?.outcome !== KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_FOUND
	) {
		return undefined;
	}
	if (check.mismatchedFields.includes(field)) return "mismatch";
	if (check.unverifiableFields.includes(field)) return "unverifiable";
	return undefined;
}

export function gcisView(
	application: KYCApplication,
	now: Date,
): GcisView | undefined {
	if (application.subject.case !== "business") return undefined;
	const business = application.subject.value;
	const check = application.registrationCheck;
	const registration =
		check?.outcome === KYCRegistrationOutcome.KYC_REGISTRATION_OUTCOME_FOUND
			? check.registration
			: undefined;
	const registry = (value: string | undefined) => value || "-";
	const rows: GcisRow[] = [
		{
			key: "company_name",
			label: "公司名稱",
			applicant: business.companyName || "-",
			registry: registry(registration?.name),
			mark: markOf(check, KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME),
		},
		{
			key: "tax_id",
			label: "統一編號",
			applicant: business.taxId || "-",
			registry: registry(registration?.taxId),
			mark: markOf(check, KYCField.KYC_FIELD_BUSINESS_TAX_ID),
		},
		{
			key: "company_address",
			label: "公司地址",
			applicant: addressText(business.companyAddress),
			registry: registry(registration?.address),
			mark: markOf(check, KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS),
		},
		{
			key: "company_register_date",
			label: "設立日期",
			applicant: dateText(business.companyRegisterDate),
			registry: dateText(registration?.setupDate),
			mark: markOf(check, KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE),
		},
		{
			key: "organization_type",
			label: "組織型態",
			applicant: "-",
			registry: registry(registration?.organizationType),
		},
		{
			key: "registration_status",
			label: "登記現況",
			applicant: "-",
			registry: registry(
				registration
					? registration.statusText ||
							registrationStatusLabel(registration.status)
					: undefined,
			),
		},
	];
	return {
		header: headerOf(application, now),
		rows,
		warning: registrationWarning(check),
	};
}

export function gcisMarkLabel(mark: GcisMark): string {
	return mark === "mismatch" ? "不一致" : "無法比對";
}

export function ratingText(
	stats: { ratingAverage?: number } | undefined,
): string | undefined {
	const rating = stats?.ratingAverage;
	if (rating === undefined || !Number.isFinite(rating) || rating <= 0) {
		return undefined;
	}
	return rating.toFixed(1);
}

export function applyRequeryResult<T extends { application?: KYCApplication }>(
	cached: T | undefined,
	check: KYCRegistrationCheck | undefined,
): T | undefined {
	if (!cached?.application || !check) return cached;
	return {
		...cached,
		application: { ...cached.application, pendingRegistrationCheck: check },
	};
}

export function kycApplicationQueryOptions(
	transport: Transport,
	applicationId: string | undefined,
) {
	return createQueryOptions(
		SellerAdminService.method.getKYCApplication,
		applicationId ? { id: applicationId } : skipToken,
		{ transport },
	);
}

export function kycApplicationQueryKey(
	transport: Transport,
	applicationId: string,
) {
	return kycApplicationQueryOptions(transport, applicationId).queryKey;
}

export function writeRequeryResult(
	queryClient: QueryClient,
	transport: Transport,
	applicationId: string,
	check: KYCRegistrationCheck | undefined,
): void {
	queryClient.setQueryData(
		kycApplicationQueryKey(transport, applicationId),
		(cached: GetKYCApplicationResponse | undefined) =>
			applyRequeryResult(cached, check),
	);
}
