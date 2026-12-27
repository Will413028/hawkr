import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	type Case,
	CaseDecision,
	type CaseFinding,
	type CaseMeasure,
	CaseMeasureRelation,
	type CaseReport,
	type DecideCaseRequestSchema,
	type ReportedContentSnapshot,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	MeasureState,
	ViolationSeverity,
	ViolationStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { fromLocalInput } from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { timeText } from "./case-snapshot";
import {
	actionsFor,
	categoriesFor,
	type DecideAction,
	reporterText,
	submissionName,
} from "./moderation-text";

export const REASON_MAX_LENGTH = 500;
export const NOTE_MAX_LENGTH = 2000;

export const DECIDE_FAILED_TEXT =
	"決定失敗，案件沒有變動；請確認網路狀態後再試一次。";
export const CASE_CONFLICT_TEXT =
	"案件剛被更新（有新的檢舉或已被處理），頁面已重新載入，請確認後再決定。";

export function canDecide(kase: Case): boolean {
	return kase.canDecide;
}

const BUYER_ACTION_KIND: Partial<Record<DecideAction, MeasureKind>> = {
	warn: MeasureKind.WARNING,
	restrict: MeasureKind.BUYER_RESTRICTION,
	ban: MeasureKind.ACCOUNT_SUSPENSION,
};

export function decideActions(kase: Case): DecideAction[] {
	return actionsFor(kase.target?.kind ?? 0).filter((action) => {
		const kind = BUYER_ACTION_KIND[action];
		return kind === undefined || kase.creatableMeasureKinds.includes(kind);
	});
}

export function hasViolationRecord(
	findings: readonly CaseFinding[],
	measures: readonly CaseMeasure[],
): boolean {
	return (
		findings.some((f) => f.status === ViolationStatus.ENFORCED) ||
		measures.some(
			(m) =>
				(m.relation === CaseMeasureRelation.CREATED ||
					m.relation === CaseMeasureRelation.REUSED) &&
				m.state !== MeasureState.REVOKED &&
				m.state !== MeasureState.ENDED,
		)
	);
}

export const REVERSE_FAILED_TEXT =
	"撤銷失敗，案件沒有變動；請確認網路狀態後再試一次。";

export function validateReverseReason(reason: string): string | undefined {
	const trimmed = trimGoSpace(reason);
	if (trimmed.length === 0) return "請填寫撤銷原因。";
	if (goTrimmedRuneCount(trimmed) > REASON_MAX_LENGTH) {
		return `撤銷原因最多 ${REASON_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export const TAKEDOWN_NO_STORE_TEXT =
	"案件沒有內容快照的店家（快照已過保留期或內容不是店家寫的），無法建立下架措施。";

export const SUBMISSION_REQUIRED_TEXT = "請選擇下架依據的送出。";

export interface SubmissionChoice {
	key: string;
	reportId: string;
	seq: number;
	label: string;
}

export function takedownSubmissions(
	reports: readonly CaseReport[],
	snapshots: readonly ReportedContentSnapshot[],
): SubmissionChoice[] {
	return reports.flatMap((report) =>
		report.submissions.flatMap((submission) => {
			const index = snapshots.findIndex(
				(s) => s.id === submission.snapshotId && s.content.case === "product",
			);
			if (index < 0) return [];
			return [
				{
					key: `${report.id}:${submission.seq}`,
					reportId: report.id,
					seq: submission.seq,
					label: `${reporterText(report)}・${submissionName(submission.seq)}・${timeText(submission.createTime)}・快照 ${index + 1}`,
				},
			];
		}),
	);
}

export function needsSubmission(kase: Case, action: DecideForm["action"]) {
	return (
		action === "takedown" && kase.target?.kind === ReportTargetKind.PRODUCT
	);
}

export function needsPeriod(action: DecideAction | ""): boolean {
	return action === "restrict" || action === "ban";
}

export type PeriodKind = "" | "until" | "lifted";

export interface DecideForm {
	decision: CaseDecision;
	action: DecideAction | "";
	category: PolicyCategory;
	reason: string;
	severity: ViolationSeverity;
	period: PeriodKind;
	endTime: string;
	note: string;
	submission: Pick<SubmissionChoice, "reportId" | "seq"> | null;
}

export const EMPTY_DECIDE_FORM: DecideForm = {
	decision: CaseDecision.UNSPECIFIED,
	action: "",
	category: 0,
	reason: "",
	severity: ViolationSeverity.UNSPECIFIED,
	period: "",
	endTime: "",
	note: "",
	submission: null,
};

export function validateDecide(
	kase: Case,
	form: DecideForm,
	recorded: boolean,
	now: Date,
): string | undefined {
	if (goTrimmedRuneCount(form.note) > NOTE_MAX_LENGTH) {
		return `給檢舉人的結果說明最多 ${NOTE_MAX_LENGTH} 字。`;
	}
	if (form.decision === CaseDecision.NO_VIOLATION) return undefined;
	if (form.decision !== CaseDecision.VIOLATION) return "請選擇決定。";
	const kind = kase.target?.kind ?? 0;
	if (form.action === "record" && recorded) return undefined;
	if (form.action === "" || !decideActions(kase).includes(form.action)) {
		return "請選擇處置。";
	}
	if (!categoriesFor(form.action, kind).includes(form.category)) {
		return "請選擇類別。";
	}
	const reason = trimGoSpace(form.reason);
	if (reason.length === 0) return "請填寫給作者的理由。";
	if (goTrimmedRuneCount(reason) > REASON_MAX_LENGTH) {
		return `給作者的理由最多 ${REASON_MAX_LENGTH} 字。`;
	}
	if (form.action === "takedown" && !kase.storeId) {
		return TAKEDOWN_NO_STORE_TEXT;
	}
	if (needsSubmission(kase, form.action) && !form.submission) {
		return SUBMISSION_REQUIRED_TEXT;
	}
	if (!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)) {
		return "請選擇嚴重度。";
	}
	if (!needsPeriod(form.action)) return undefined;
	if (form.period === "lifted") return undefined;
	if (form.period !== "until") return "請選擇期限。";
	if (form.endTime === "") return "請填寫到期時間。";
	const end = fromLocalInput(form.endTime);
	if (!end) return "到期時間的格式不正確。";
	if (end.getTime() <= now.getTime()) return "到期時間必須晚於現在。";
	return undefined;
}

function buyerPeriod(form: DecideForm) {
	if (form.period === "lifted") {
		return { period: { case: "untilLifted" as const, value: true } };
	}
	const end = fromLocalInput(form.endTime);
	if (!end) throw new Error("end time is not a valid time");
	return {
		period: { case: "endTime" as const, value: timestampFromDate(end) },
	};
}

export function buildDecide(
	kase: Case,
	form: DecideForm,
): MessageInitShape<typeof DecideCaseRequestSchema> {
	const note = trimGoSpace(form.note);
	const base = {
		id: kase.id,
		etag: kase.etag,
		decision: form.decision,
		...(note ? { note } : {}),
	};
	if (form.decision !== CaseDecision.VIOLATION) return base;
	const { action, category, severity } = form;
	const reason = trimGoSpace(form.reason);
	if (action === "" || action === "record") return base;
	if (action === "hide") {
		return {
			...base,
			action: { case: "hide", value: { category, severity, reason } },
		};
	}
	if (action === "takedown") {
		return {
			...base,
			action: {
				case: "measure",
				value: {
					reason,
					target: {
						case: "contentTakedown",
						value: {
							category,
							severity,
							...(needsSubmission(kase, action) && form.submission
								? {
										submission: {
											reportId: form.submission.reportId,
											seq: form.submission.seq,
										},
									}
								: {}),
						},
					},
				},
			},
		};
	}
	const kind =
		action === "warn"
			? { case: "warning" as const, value: {} }
			: action === "restrict"
				? { case: "restriction" as const, value: buyerPeriod(form) }
				: { case: "suspension" as const, value: buyerPeriod(form) };
	return {
		...base,
		action: {
			case: "measure",
			value: {
				reason,
				target: { case: "buyer", value: { category, severity, kind } },
			},
		},
	};
}
