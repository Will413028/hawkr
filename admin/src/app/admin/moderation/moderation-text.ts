import {
	CaseAction,
	CaseDecision,
	type CaseReport,
	CaseState,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	type ReportOutcome,
	ReportTargetKind,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ContentKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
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

const ACTION_TEXT: Record<
	Exclude<CaseAction, CaseAction.UNSPECIFIED>,
	string
> = {
	[CaseAction.HIDE]: "隱藏內容",
	[CaseAction.WARN]: "警告買家",
	[CaseAction.BAN]: "停權買家",
	[CaseAction.TAKEDOWN]: "下架店家內容",
};

export function caseActionText(action: CaseAction): string {
	return textOf(ACTION_TEXT, action);
}

export function reportOutcomeText(outcome: ReportOutcome | undefined): string {
	return staffTextOrUnknown(
		outcome === undefined
			? adminModerationCaseReportOutcomeUnset()
			: moderationReportOutcome(outcome),
	);
}

export function actionsFor(kind: ReportTargetKind): readonly CaseAction[] {
	switch (kind) {
		case ReportTargetKind.POST:
			return [CaseAction.TAKEDOWN];
		case ReportTargetKind.COMMENT:
		case ReportTargetKind.FORUM_ENTRY:
			return [
				CaseAction.HIDE,
				CaseAction.WARN,
				CaseAction.BAN,
				CaseAction.TAKEDOWN,
			];
		case ReportTargetKind.BUYER:
			return [CaseAction.WARN, CaseAction.BAN];
		case ReportTargetKind.REVIEW:
			return [CaseAction.HIDE, CaseAction.WARN, CaseAction.BAN];
		case ReportTargetKind.CHAT_MESSAGE:
			return [
				CaseAction.HIDE,
				CaseAction.WARN,
				CaseAction.BAN,
				CaseAction.TAKEDOWN,
			];
		case ReportTargetKind.REVIEW_REPLY:
			return [CaseAction.TAKEDOWN];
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
};

export function categoriesFor(
	action: CaseAction,
	targetKind: ReportTargetKind,
): readonly PolicyCategory[] {
	if (action !== CaseAction.TAKEDOWN) return COMMUNITY_ASSESSABLE_CATEGORIES;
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
