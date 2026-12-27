import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { CommunityReport } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import type {
	CreateReportResponse,
	GetMyReportResponse,
	StoreReport,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/report_pb";
import { ContentKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { goTrimmedRuneCount } from "@hawkr/api/text/server-text";
import { SELLER_CREATE_REPORT_REQUEST_CATEGORY } from "@hawkr/ui-text/accepted";
import type { UiMessage } from "@hawkr/ui-text/format";
import {
	commonPolicyCategory,
	moderationCommunityReportOutcomeUnset,
	moderationReportOutcome,
	sellerReportOutcome,
	sellerStoreReportOutcomeUnset,
} from "@hawkr/ui-text/keys";
import { reporterSelectableFor } from "@hawkr/ui-text/policy-applicability";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export const DESCRIPTION_MAX = 2000;
export const ORDER_NO_MAX = 64;
export const EVIDENCE_MAX = 5;

const SELECTABLE: ReadonlySet<PolicyCategory> = new Set(
	SELLER_CREATE_REPORT_REQUEST_CATEGORY,
);

export interface CategoryOption {
	value: PolicyCategory;
	label: string;
}

export function reportCategoryOptions(ut: UiText): CategoryOption[] {
	const options: CategoryOption[] = [];
	for (const value of SELLER_CREATE_REPORT_REQUEST_CATEGORY) {
		const label = optionalText(ut, commonPolicyCategory(value));
		if (label !== undefined) options.push({ value, label });
	}
	return options;
}

export type ReportFormError =
	| "categoryRequired"
	| "descriptionRequired"
	| "descriptionTooLong"
	| "orderNoTooLong";

export interface ReportDraft {
	category: PolicyCategory | undefined;
	description: string;
	orderNo: string;
}

export function validateReportDraft(
	draft: ReportDraft,
): Partial<Record<"category" | "description" | "orderNo", ReportFormError>> {
	const errors: ReturnType<typeof validateReportDraft> = {};
	if (draft.category === undefined || !SELECTABLE.has(draft.category)) {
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

export function reportSuccessText(
	response: Pick<CreateReportResponse, "supplemented" | "notice">,
	received: string,
): string {
	if (response.supplemented && response.notice?.message) {
		return response.notice.message;
	}
	return received;
}

export function storeReportOutcomeMessage(
	report: Pick<StoreReport, "outcome">,
): UiMessage | undefined {
	return report.outcome === undefined
		? sellerStoreReportOutcomeUnset()
		: sellerReportOutcome(report.outcome);
}

export function communityReportOutcomeMessage(
	report: Pick<CommunityReport, "outcome">,
): UiMessage | undefined {
	return report.outcome === undefined
		? moderationCommunityReportOutcomeUnset()
		: moderationReportOutcome(report.outcome);
}

export function ownEvidenceCount(
	detail: Pick<GetMyReportResponse, "supplements" | "evidence">,
): number {
	const inSupplements = new Set(
		detail.supplements.flatMap((s) => s.evidencePositions),
	);
	return detail.evidence.filter((e) => !inSupplements.has(e.position)).length;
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
	const options: CategoryOption[] = [];
	for (const value of reporterSelectableFor(COMMUNITY_CONTENT_KIND[kind])) {
		const label = optionalText(ut, commonPolicyCategory(value));
		if (label !== undefined) options.push({ value, label });
	}
	return options;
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
