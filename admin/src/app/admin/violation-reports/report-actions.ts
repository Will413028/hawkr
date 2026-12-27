import type { MessageInitShape } from "@bufbuild/protobuf";
import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	type Case,
	CaseDecision,
	type CaseTargetSchema,
	type ChangeCaseSeverityRequestSchema,
	type CreateCaseNoteRequestSchema,
	type DecideCaseRequestSchema,
	type DecisionOption,
	type MoveReportRequestSchema,
	type OutcomeOption,
	type Report,
	type ResolveReportRequestSchema,
	type TriageReportRequestSchema,
	type TriageTarget,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";

import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportOutcome } from "@hawkr/api/gen/hawkr/seller/v1alpha1/report_pb";
import {
	MeasureState,
	ViolationSeverity,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { violationSeverityText } from "@/app/admin/merchants/[id]/measure";
import {
	SOURCE_REPORTS_MAX,
	VIOLATION_SEVERITY_OPTIONS,
} from "@/app/admin/merchants/[id]/violation-measure";
import { policyCategoryText } from "@/lib/policy-category";
import { reportOutcomeText } from "./report-text";

export const RESULT_NOTE_MAX_LENGTH = 2000;
export const SEVERITY_NOTE_MAX_LENGTH = 2000;

export const REPORT_CONFLICT_TEXT =
	"這筆通報剛被更新，頁面已重新載入；請確認最新狀態後再操作。";
export const CASE_CONFLICT_TEXT =
	"這個案件剛被更新，頁面已重新載入；請確認最新狀態後再操作。";

export const TARGET_CASE_CONFLICT_TEXT = "要移入的案件剛被更新，請重新選擇。";
export const CATEGORY_CASE_OPENED_TEXT =
	"這個類別剛有進行中的案件，請重新選擇。";

export function reportConflictText(
	metadata: Readonly<Record<string, string>>,
): string {
	switch (metadata.conflictTarget) {
		case "target_case":
			return TARGET_CASE_CONFLICT_TEXT;
		case "category_case_opened":
			return CATEGORY_CASE_OPENED_TEXT;
		default:
			return REPORT_CONFLICT_TEXT;
	}
}

export const TRIAGE_FAILED_TEXT =
	"分案失敗，通報沒有變動；請確認網路狀態後再試一次。";
export const MOVE_FAILED_TEXT =
	"移動失敗，通報沒有變動；請確認網路狀態後再試一次。";
export const RESOLVE_FAILED_TEXT =
	"設定結果失敗，通報沒有變動；請確認網路狀態後再試一次。";
export const DECIDE_FAILED_TEXT =
	"結案失敗，案件沒有變動；請確認網路狀態後再試一次。";
export const SEVERITY_FAILED_TEXT =
	"改嚴重度失敗，案件沒有變動；請確認網路狀態後再試一次。";

export const SOURCE_CASE_CLOSED_TEXT =
	"原案件的通報都已移走，原案件已自動關閉。";

export function unseenSupplementsText(count: number): string {
	return `有 ${count} 筆通報有還沒看過的補充。`;
}

export const NEW_SUPPLEMENTS_BADGE = "新的補充";

function tooLong(value: string, max: number): boolean {
	return goTrimmedRuneCount(value) > max;
}

export interface AssessForm {
	category: PolicyCategory;
	severity: ViolationSeverity;
}

export const EMPTY_ASSESS_FORM: AssessForm = {
	category: PolicyCategory.UNSPECIFIED,
	severity: ViolationSeverity.UNSPECIFIED,
};

export const SEVERITY_OPTIONS = VIOLATION_SEVERITY_OPTIONS;

export function targetOf(
	targets: readonly TriageTarget[],
	category: PolicyCategory,
): TriageTarget | undefined {
	return targets.find((target) => target.category === category);
}

export function assessNotice(
	category: PolicyCategory,
	targets: readonly TriageTarget[],
): { kind: "join" | "open"; text: string } | undefined {
	const target = targetOf(targets, category);
	if (!target) return undefined;
	const name = policyCategoryText(category);
	if (target.caseId) {
		return {
			kind: "join",
			text: `這家店的「${name}」已有進行中的案件（嚴重度：${violationSeverityText(target.severity)}，${target.caseReportCount} 筆通報），分案後會加入那個案件。`,
		};
	}
	return {
		kind: "open",
		text: `這家店的「${name}」沒有進行中的案件，分案後會開一個新案件，請選擇嚴重度。`,
	};
}

export function validateAssess(
	form: AssessForm,
	targets: readonly TriageTarget[],
): string | undefined {
	const target = targetOf(targets, form.category);
	if (!target) return "請選擇平台判定類別。";
	if (!target.caseId && !SEVERITY_OPTIONS.includes(form.severity)) {
		return "請選擇嚴重度。";
	}
	return undefined;
}

export function buildTarget(
	form: AssessForm,
	targets: readonly TriageTarget[],
): MessageInitShape<typeof CaseTargetSchema> {
	const target = targetOf(targets, form.category);
	if (target?.caseId) {
		return {
			target: {
				case: "join",
				value: { caseId: target.caseId, etag: target.caseEtag },
			},
		};
	}
	return {
		target: { case: "openNew", value: { severity: form.severity } },
	};
}

export function buildTriage(
	report: Pick<Report, "id" | "etag" | "triageTargets">,
	form: AssessForm,
): MessageInitShape<typeof TriageReportRequestSchema> {
	return {
		id: report.id,
		assessedCategory: form.category,
		target: buildTarget(form, report.triageTargets),
		etag: report.etag,
	};
}

export function buildMove(
	report: Pick<Report, "id" | "etag" | "triageTargets">,
	form: AssessForm,
): MessageInitShape<typeof MoveReportRequestSchema> {
	return {
		id: report.id,
		assessedCategory: form.category,
		target: buildTarget(form, report.triageTargets),
		etag: report.etag,
	};
}

export interface ResolveForm {
	outcome: ReportOutcome;

	note: string;
}

export const EMPTY_RESOLVE_FORM: ResolveForm = {
	outcome: ReportOutcome.UNSPECIFIED,
	note: "",
};

export function negatesAsSource(
	options: readonly Pick<OutcomeOption, "outcome" | "negatesSource">[],
	outcome: ReportOutcome,
): boolean {
	return options.some(
		(option) => option.outcome === outcome && option.negatesSource,
	);
}

export const NEGATING_OUTCOME_TEXT =
	"結果是未違規、內容不足或濫報的通報，不能當新認定的來源。";

export function livingSourceMeasures(
	measures: readonly Pick<Measure, "id" | "state">[],
): string[] {
	return measures
		.filter((measure) => measure.state !== MeasureState.REVOKED)
		.map((measure) => measure.id);
}

export function sourceMeasureNoticeText(
	measureId: string,
	outcome: ReportOutcome,
): string {
	return `這筆通報已是措施 ${measureId} 的依據來源。設為${reportOutcomeText(outcome)}不會撤銷那個措施；如果它只依據這筆通報，請到措施詳情撤銷認定。`;
}

export function validateResolve(
	form: ResolveForm,
	availableOutcomes: readonly Pick<OutcomeOption, "outcome">[],
): string | undefined {
	if (!availableOutcomes.some((option) => option.outcome === form.outcome)) {
		return "請選擇結果。";
	}
	if (tooLong(form.note, RESULT_NOTE_MAX_LENGTH)) {
		return `結果說明最多 ${RESULT_NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function buildResolve(
	report: Pick<Report, "id" | "etag">,
	form: ResolveForm,
): MessageInitShape<typeof ResolveReportRequestSchema> {
	return {
		id: report.id,
		outcome: form.outcome,
		note: trimGoSpace(form.note),
		etag: report.etag,
	};
}

export interface DecideForm {
	decision: CaseDecision;

	note: string;
}

export const EMPTY_DECIDE_FORM: DecideForm = {
	decision: CaseDecision.UNSPECIFIED,
	note: "",
};

export function validateDecide(
	form: DecideForm,
	options: readonly Pick<DecisionOption, "decision">[],
): string | undefined {
	if (!options.some((option) => option.decision === form.decision)) {
		return "請選擇結案結果。";
	}
	if (tooLong(form.note, RESULT_NOTE_MAX_LENGTH)) {
		return `結果說明最多 ${RESULT_NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function buildDecide(
	kase: Pick<Case, "id" | "etag">,
	form: DecideForm,
): MessageInitShape<typeof DecideCaseRequestSchema> {
	return {
		id: kase.id,
		decision: form.decision,
		note: trimGoSpace(form.note),
		etag: kase.etag,
	};
}

export function bringInText(
	unresolvedReportCount: number,
	defaultOutcome: ReportOutcome | undefined,
): string {
	const first = "結案後不能重開。";
	if (
		defaultOutcome === undefined ||
		defaultOutcome === ReportOutcome.UNSPECIFIED ||
		unresolvedReportCount <= 0
	) {
		return first;
	}
	return `${first}還沒有結果的 ${unresolvedReportCount} 筆通報會帶入「${reportOutcomeText(defaultOutcome)}」。`;
}

export interface SeverityForm {
	severity: ViolationSeverity;

	note: string;
}

export const EMPTY_SEVERITY_FORM: SeverityForm = {
	severity: ViolationSeverity.UNSPECIFIED,
	note: "",
};

export function validateSeverity(
	form: SeverityForm,
	current: ViolationSeverity,
): string | undefined {
	if (!SEVERITY_OPTIONS.includes(form.severity)) return "請選擇嚴重度。";
	if (form.severity === current) return "嚴重度和目前相同。";
	const note = trimGoSpace(form.note);
	if (note.length === 0 || tooLong(note, SEVERITY_NOTE_MAX_LENGTH)) {
		return `請填寫原因，最多 ${SEVERITY_NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function buildChangeSeverity(
	kase: Pick<Case, "id" | "etag">,
	form: SeverityForm,
): MessageInitShape<typeof ChangeCaseSeverityRequestSchema> {
	return {
		id: kase.id,
		severity: form.severity,
		note: trimGoSpace(form.note),
		etag: kase.etag,
	};
}

export function buildCreateCaseNote(
	caseId: string,
	body: string,
): MessageInitShape<typeof CreateCaseNoteRequestSchema> {
	return { caseId, note: { body: trimGoSpace(body) } };
}

export const SOURCE_OVERFLOW_TEXT = `這個案件超過 ${SOURCE_REPORTS_MAX} 筆可以當來源的通報，已預先勾選最早的 ${SOURCE_REPORTS_MAX} 筆。`;
