import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	type LiftCorrectionSchema,
	type MatchReview,
	MatchReviewDecision,
	MatchReviewStatus,
	type ResolveMatchReviewRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	EMPTY_IMAGE_SELECTION,
	hasImageChoice,
	IMAGE_CHOICE_REQUIRED_TEXT,
	type ImageSelection,
	violatingImagesValue,
} from "@/app/admin/governance/violating-images";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import type { BadgeVariant } from "@/components/UI/StatusBadge";
import { ShownError } from "@/lib/error-text";
import { categoriesForSubjectKinds } from "@/lib/policy-category";

export const MATCH_REVIEW_CONFLICT_TEXT =
	"這筆待審剛被其他人更新，已重新載入最新內容；請確認後再送出。";

const STATUS_TEXT: Record<
	Exclude<MatchReviewStatus, MatchReviewStatus.UNSPECIFIED>,
	{ label: string; variant: BadgeVariant }
> = {
	[MatchReviewStatus.OPEN]: { label: "待審", variant: "warning" },
	[MatchReviewStatus.RELEASED]: { label: "已放行", variant: "success" },
	[MatchReviewStatus.CONFIRMED]: { label: "已確認重刊", variant: "danger" },
	[MatchReviewStatus.VOIDED]: { label: "已失效", variant: "gray" },
};

export function matchReviewStatusBadge(status: MatchReviewStatus): {
	label: string;
	variant: BadgeVariant;
} {
	return (
		(
			STATUS_TEXT as Record<
				number,
				(typeof STATUS_TEXT)[MatchReviewStatus.OPEN] | undefined
			>
		)[status] ?? { label: "未知狀態", variant: "gray" }
	);
}

export function canResolve(review: MatchReview): boolean {
	return review.canResolve && review.status === MatchReviewStatus.OPEN;
}

export function contentHref(review: MatchReview): string | undefined {
	switch (review.contentKind) {
		case SubjectKind.PRODUCT:
			return `/admin/products/${review.contentId}`;
		default:
			return undefined;
	}
}

export function confirmCategoryOptions(
	review: MatchReview,
): readonly PolicyCategory[] {
	return categoriesForSubjectKinds([review.contentKind]);
}

export interface ConfirmForm {
	category: PolicyCategory;
	severity: ViolationSeverity;
	statement: string;
	note: string;
	images: ImageSelection;
}

export const EMPTY_CONFIRM_FORM: ConfirmForm = {
	category: PolicyCategory.UNSPECIFIED,
	severity: ViolationSeverity.UNSPECIFIED,
	statement: "",
	note: "",
	images: EMPTY_IMAGE_SELECTION,
};

export function validateConfirm(
	review: MatchReview,
	form: ConfirmForm,
): string | null {
	if (
		form.category !== PolicyCategory.UNSPECIFIED &&
		!confirmCategoryOptions(review).includes(form.category)
	) {
		return "這個違規類別不適用這種內容";
	}
	if (
		form.severity !== ViolationSeverity.UNSPECIFIED &&
		!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)
	) {
		return "嚴重度不是可選的值";
	}
	return null;
}

export function buildConfirm(
	review: MatchReview,
	form: ConfirmForm,
): MessageInitShape<typeof ResolveMatchReviewRequestSchema> {
	const problem = validateConfirm(review, form);
	if (problem) throw new ShownError(problem);
	const snapshot = review.contentSnapshot;
	const hasImages = (snapshot?.images.length ?? 0) > 0;
	if (hasImages && !hasImageChoice(form.images)) {
		throw new ShownError(IMAGE_CHOICE_REQUIRED_TEXT);
	}
	return {
		id: review.id,
		etag: review.etag,
		decision: MatchReviewDecision.CONFIRM,
		category: form.category,
		severity: form.severity,
		statement: form.statement.trim(),
		note: form.note.trim(),
		...(snapshot ? { snapshotId: snapshot.snapshotId } : {}),
		...(hasImages
			? { violatingImages: violatingImagesValue(form.images) }
			: {}),
	};
}

export function buildRelease(
	review: MatchReview,
	note: string,
	correction: MessageInitShape<typeof LiftCorrectionSchema>,
): MessageInitShape<typeof ResolveMatchReviewRequestSchema> {
	return {
		correction,
		id: review.id,
		etag: review.etag,
		decision: MatchReviewDecision.RELEASE,
		note: note.trim(),
	};
}
