import {
	CaseDecision,
	CaseMeasureRelation,
	type CaseReport,
	CaseState,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	type ReportOutcome,
	ReportTargetKind,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	ContentKind,
	ViolationStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	adminModerationCaseReportOutcomeUnset,
	moderationReportOutcome,
	moderationReportTargetKind,
} from "@hawkr/ui-text/keys";
import {
	COMMUNITY_ASSESSABLE_CATEGORIES,
	categoriesForContentKinds,
} from "@/lib/policy-category";
import { staffTextOrUnknown, unknownText } from "@/lib/ui-text";

function textOf<E extends number>(
	table: Partial<Record<E, string>>,
	value: E,
): string {
	return table[value] ?? unknownText();
}

export const TARGET_KIND_OPTIONS: readonly ReportTargetKind[] = [
	ReportTargetKind.POST,
	ReportTargetKind.COMMENT,
	ReportTargetKind.FORUM_ENTRY,
	ReportTargetKind.BUYER,
	ReportTargetKind.REVIEW,
	ReportTargetKind.CHAT_MESSAGE,
	ReportTargetKind.REVIEW_REPLY,
	ReportTargetKind.PRODUCT,
	ReportTargetKind.STORE,
];

export function targetKindText(kind: ReportTargetKind): string {
	return staffTextOrUnknown(moderationReportTargetKind(kind));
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
	| "hide"
	| "warn"
	| "restrict"
	| "ban"
	| "takedown"
	| "record";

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

export function isStoreLevelTarget(kind: ReportTargetKind): boolean {
	return kind === ReportTargetKind.PRODUCT || kind === ReportTargetKind.STORE;
}

export function submissionName(seq: number): string {
	return seq === 0 ? "原檢舉" : `補充 ${seq}`;
}

export function actionsFor(kind: ReportTargetKind): readonly DecideAction[] {
	switch (kind) {
		case ReportTargetKind.POST:
		case ReportTargetKind.REVIEW_REPLY:
		case ReportTargetKind.PRODUCT:
			return ["takedown"];
		case ReportTargetKind.COMMENT:
		case ReportTargetKind.FORUM_ENTRY:
		case ReportTargetKind.CHAT_MESSAGE:
			return ["hide", "warn", "restrict", "ban", "takedown"];
		case ReportTargetKind.BUYER:
			return ["warn", "restrict", "ban"];
		case ReportTargetKind.REVIEW:
			return ["hide", "warn", "restrict", "ban"];
		default:
			return [];
	}
}

const CONTENT_KIND_BY_TARGET_KIND: Partial<
	Record<ReportTargetKind, ContentKind>
> = {
	[ReportTargetKind.POST]: ContentKind.POST,
	[ReportTargetKind.COMMENT]: ContentKind.COMMENT,
	[ReportTargetKind.FORUM_ENTRY]: ContentKind.FORUM_ENTRY,
	[ReportTargetKind.CHAT_MESSAGE]: ContentKind.CHAT_MESSAGE,
	[ReportTargetKind.REVIEW_REPLY]: ContentKind.REVIEW_REPLY,
	[ReportTargetKind.PRODUCT]: ContentKind.PRODUCT,
};

export function categoriesFor(
	action: DecideAction | "",
	targetKind: ReportTargetKind,
): readonly PolicyCategory[] {
	if (action !== "takedown") return COMMUNITY_ASSESSABLE_CATEGORIES;
	const contentKind = CONTENT_KIND_BY_TARGET_KIND[targetKind];
	return contentKind === undefined
		? []
		: categoriesForContentKinds([contentKind]);
}

export function reporterText(report: CaseReport): string {
	switch (report.reporter.case) {
		case "reporterBuyerId":
			return `檢舉人（買家）${report.reporter.value}`;
		case "reporterStoreId":
			return `檢舉人（店家）${report.reporter.value}`;
		default:
			return `檢舉人 ${unknownText()}`;
	}
}
