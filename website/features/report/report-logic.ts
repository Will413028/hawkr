import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	type MyReportItem,
	ReportTargetKind,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ContentKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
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

const TARGET_CONTENT_KIND: Partial<Record<ReportTargetKind, ContentKind>> = {
	[ReportTargetKind.POST]: ContentKind.POST,
	[ReportTargetKind.COMMENT]: ContentKind.COMMENT,
	[ReportTargetKind.FORUM_ENTRY]: ContentKind.FORUM_ENTRY,
	[ReportTargetKind.BUYER]: ContentKind.BUYER,
	[ReportTargetKind.REVIEW]: ContentKind.REVIEW,
	[ReportTargetKind.CHAT_MESSAGE]: ContentKind.CHAT_MESSAGE,
	[ReportTargetKind.REVIEW_REPLY]: ContentKind.REVIEW_REPLY,
	[ReportTargetKind.PRODUCT]: ContentKind.PRODUCT,
	[ReportTargetKind.STORE]: ContentKind.STORE,
};

function categoriesFor(kind: ReportTargetKind): readonly PolicyCategory[] {
	const contentKind = TARGET_CONTENT_KIND[kind];
	return contentKind === undefined ? [] : reporterSelectableFor(contentKind);
}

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
	kind: ReportTargetKind,
): CategoryOption[] {
	return categoryOptions(ut, categoriesFor(kind));
}

export type ReportFormError =
	| "categoryRequired"
	| "descriptionRequired"
	| "descriptionTooLong"
	| "orderNoTooLong";

export interface ReportDraft {
	targetKind: ReportTargetKind;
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
		!categoriesFor(draft.targetKind).includes(draft.category)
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
	review: ContentKind.REVIEW,
	chatMessage: ContentKind.CHAT_MESSAGE,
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
