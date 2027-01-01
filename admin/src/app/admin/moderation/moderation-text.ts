import { ViolationStatus } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	CaseDecision,
	CaseMeasureRelation,
	type CaseReport,
	CaseState,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import type { ReportOutcome } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	adminModerationCaseReportOutcomeUnset,
	commonSubjectKind,
	moderationReportOutcome,
} from "@hawkr/ui-text/keys";
import {
	COMMUNITY_ASSESSABLE_CATEGORIES,
	categoriesForSubjectKinds,
} from "@/lib/policy-category";
import { staffTextOrUnknown, unknownText } from "@/lib/ui-text";

function textOf<E extends number>(
	table: Partial<Record<E, string>>,
	value: E,
): string {
	return table[value] ?? unknownText();
}

export const TARGET_KIND_OPTIONS: readonly SubjectKind[] = [
	SubjectKind.POST,
	SubjectKind.COMMENT,
	SubjectKind.FORUM_ENTRY,
	SubjectKind.BUYER,
	SubjectKind.REVIEW,
	SubjectKind.CHAT_MESSAGE,
	SubjectKind.REVIEW_REPLY,
	SubjectKind.PRODUCT,
	SubjectKind.STORE,
];

export function targetKindText(kind: SubjectKind): string {
	return staffTextOrUnknown(commonSubjectKind(kind));
}

const CASE_STATE_TEXT: Record<
	Exclude<CaseState, CaseState.UNSPECIFIED>,
	string
> = {
	[CaseState.OPEN]: "進行中",
	[CaseState.CLOSED]: "已結案",
};

export function caseStateText(state: CaseState): string {
	return textOf(CASE_STATE_TEXT, state);
}

export function caseStateVariant(state: CaseState): "warning" | "gray" {
	return state === CaseState.OPEN ? "warning" : "gray";
}

const DECISION_TEXT: Record<
	Exclude<CaseDecision, CaseDecision.UNSPECIFIED>,
	string
> = {
	[CaseDecision.VIOLATION]: "違規",
	[CaseDecision.NO_VIOLATION]: "不違規",
};

export function caseDecisionText(decision: CaseDecision): string {
	return textOf(DECISION_TEXT, decision);
}

export type DecideAction =
	"hide" | "warn" | "restrict" | "ban" | "takedown" | "record";

const ACTION_TEXT: Record<DecideAction, string> = {
	hide: "隱藏內容",
	warn: "警告買家",
	restrict: "限制買家功能",
	ban: "停權買家",
	takedown: "下架店家內容",
	record: "不新增處分（依本案已有的認定或沿用的處分）",
};

export function caseActionText(action: DecideAction): string {
	return ACTION_TEXT[action];
}

const RELATION_TEXT: Record<
	Exclude<CaseMeasureRelation, CaseMeasureRelation.UNSPECIFIED>,
	string
> = {
	[CaseMeasureRelation.CREATED]: "本案建立",
	[CaseMeasureRelation.REUSED]: "沿用既有處分",
	[CaseMeasureRelation.LINKED]: "直接處分連上",
};

export function caseMeasureRelationText(relation: CaseMeasureRelation): string {
	return textOf(RELATION_TEXT, relation);
}

const FINDING_STATUS_TEXT: Record<
	Exclude<ViolationStatus, ViolationStatus.UNSPECIFIED>,
	string
> = {
	[ViolationStatus.ENFORCED]: "成立",
	[ViolationStatus.REVOKED]: "已撤銷",
};

export function findingStatusText(status: ViolationStatus): string {
	return textOf(FINDING_STATUS_TEXT, status);
}

export function reportOutcomeText(outcome: ReportOutcome | undefined): string {
	return staffTextOrUnknown(
		outcome === undefined
			? adminModerationCaseReportOutcomeUnset()
			: moderationReportOutcome(outcome),
	);
}

export function isStoreLevelTarget(kind: SubjectKind): boolean {
	return kind === SubjectKind.PRODUCT || kind === SubjectKind.STORE;
}

export function submissionName(seq: number): string {
	return seq === 0 ? "原檢舉" : `補充 ${seq}`;
}

export function actionsFor(kind: SubjectKind): readonly DecideAction[] {
	switch (kind) {
		case SubjectKind.POST:
		case SubjectKind.REVIEW_REPLY:
		case SubjectKind.PRODUCT:
			return ["takedown"];
		case SubjectKind.COMMENT:
		case SubjectKind.FORUM_ENTRY:
		case SubjectKind.CHAT_MESSAGE:
			return ["hide", "warn", "restrict", "ban", "takedown"];
		case SubjectKind.BUYER:
			return ["warn", "restrict", "ban"];
		case SubjectKind.REVIEW:
			return ["hide", "warn", "restrict", "ban"];
		default:
			return [];
	}
}

export function categoriesFor(
	action: DecideAction | "",
	targetKind: SubjectKind,
): readonly PolicyCategory[] {
	return action === "takedown"
		? categoriesForSubjectKinds([targetKind])
		: COMMUNITY_ASSESSABLE_CATEGORIES;
}

export function reporterParty(
	report: Pick<CaseReport, "reporter">,
): { kind: "buyer" | "store"; id: string } | undefined {
	switch (report.reporter.case) {
		case "reporterBuyerId":
			return { kind: "buyer", id: report.reporter.value };
		case "reporterStoreId":
			return { kind: "store", id: report.reporter.value };
		default:
			return undefined;
	}
}

export function reporterKindText(report: Pick<CaseReport, "reporter">): string {
	switch (report.reporter.case) {
		case "reporterBuyerId":
			return "檢舉人（買家）";
		case "reporterStoreId":
			return "檢舉人（店家）";
		default:
			return `檢舉人 ${unknownText()}`;
	}
}
