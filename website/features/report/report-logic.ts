import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import type { MyReportItem } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { goTrimmedRuneCount } from "@hawkr/api/text/server-text";
import type { UiMessage } from "@hawkr/ui-text/format";
import {
	commonPolicyCategory,
	moderationMyReportItemOutcomeUnset,
	moderationReportOutcome,
} from "@hawkr/ui-text/keys";
import { reporterSelectableFor } from "@hawkr/ui-text/policy-applicability";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export const DESCRIPTION_MAX = 2000;
export const ORDER_NO_MAX = 64;
export const EVIDENCE_MAX = 5;

export interface CategoryOption {
	value: PolicyCategory;
	label: string;
}

function categoryOptions(
	ut: UiText,
	categories: readonly PolicyCategory[],
): CategoryOption[] {
	const options: CategoryOption[] = [];
	for (const value of categories) {
		const label = optionalText(ut, commonPolicyCategory(value));
		if (label !== undefined) options.push({ value, label });
	}
	return options;
}

export function reportCategoryOptions(
	ut: UiText,
	kind: SubjectKind,
): CategoryOption[] {
	return categoryOptions(ut, reporterSelectableFor(kind));
}

export type ReportFormError =
	| "categoryRequired"
	| "descriptionRequired"
	| "descriptionTooLong"
	| "orderNoTooLong";

export interface ReportDraft {
	targetKind: SubjectKind;
	category: PolicyCategory | undefined;
	description: string;
	orderNo: string;
}

export function validateReportDraft(
	draft: ReportDraft,
): Partial<Record<"category" | "description" | "orderNo", ReportFormError>> {
	const errors: ReturnType<typeof validateReportDraft> = {};
	if (
		draft.category === undefined ||
		!reporterSelectableFor(draft.targetKind).includes(draft.category)
	) {
		errors.category = "categoryRequired";
	}
	const length = goTrimmedRuneCount(draft.description);
	if (length === 0) errors.description = "descriptionRequired";
	else if (length > DESCRIPTION_MAX) errors.description = "descriptionTooLong";
	if (goTrimmedRuneCount(draft.orderNo) > ORDER_NO_MAX) {
		errors.orderNo = "orderNoTooLong";
	}
	return errors;
}

export function reportOutcomeMessage(
	report: Pick<MyReportItem, "outcome">,
): UiMessage | undefined {
	return report.outcome === undefined
		? moderationMyReportItemOutcomeUnset()
		: moderationReportOutcome(report.outcome);
}

export type SupplementFormError = "descriptionRequired" | "descriptionTooLong";

export function validateSupplementDescription(
	description: string,
): SupplementFormError | undefined {
	const length = goTrimmedRuneCount(description);
	if (length === 0) return "descriptionRequired";
	if (length > DESCRIPTION_MAX) return "descriptionTooLong";
	return undefined;
}

const COMMUNITY_CONTENT_KIND = {
	review: SubjectKind.REVIEW,
	chatMessage: SubjectKind.CHAT_MESSAGE,
} as const;

export type CommunityReportKind = keyof typeof COMMUNITY_CONTENT_KIND;

export function communityReportCategoryOptions(
	ut: UiText,
	kind: CommunityReportKind,
): CategoryOption[] {
	return categoryOptions(
		ut,
		reporterSelectableFor(COMMUNITY_CONTENT_KIND[kind]),
	);
}

export function communityDescriptionRequired(
	category: PolicyCategory | undefined,
): boolean {
	return category === PolicyCategory.OTHER;
}

export function validateCommunityReport(draft: {
	kind: CommunityReportKind;
	category: PolicyCategory | undefined;
	description: string;
}): Partial<
	Record<
		"category" | "description",
		"categoryRequired" | "descriptionRequired" | "descriptionTooLong"
	>
> {
	const errors: ReturnType<typeof validateCommunityReport> = {};
	if (
		draft.category === undefined ||
		!reporterSelectableFor(COMMUNITY_CONTENT_KIND[draft.kind]).includes(
			draft.category,
		)
	) {
		errors.category = "categoryRequired";
	}
	const length = goTrimmedRuneCount(draft.description);
	if (length > DESCRIPTION_MAX) {
		errors.description = "descriptionTooLong";
	} else if (communityDescriptionRequired(draft.category) && length === 0) {
		errors.description = "descriptionRequired";
	}
	return errors;
}
