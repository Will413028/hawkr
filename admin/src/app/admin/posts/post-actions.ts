import type { MessageInitShape } from "@bufbuild/protobuf";
import { ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type { AdminPost } from "@hawkr/api/gen/hawkr/admin/social/v1alpha1/social_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import type { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import {
	hasImageChoice,
	IMAGE_CHOICE_REQUIRED_TEXT,
	type ImageSelection,
	violatingImagesValue,
} from "@/app/admin/governance/violating-images";
import {
	NOTE_MAX_LENGTH,
	STATEMENT_MAX_LENGTH,
} from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { ShownError } from "@/lib/error-text";
import { categoriesForSubjectKinds } from "@/lib/policy-category";

export const POSTS_PAGE_SIZE = 20;

export function listPostsRequest(takenDownOnly: boolean, pageToken: string) {
	return { pageSize: POSTS_PAGE_SIZE, pageToken, takenDownOnly };
}

export function takedownMeasureOf(post: AdminPost): string | undefined {
	return post.takedownMeasureId || undefined;
}

export interface TakedownForm {
	category: PolicyCategory;
	severity: ViolationSeverity;

	statement: string;

	note: string;
}

export interface TakedownContentVersion {
	contentIdentity: string;
	hasImages: boolean;
	selection: ImageSelection;
}

export interface TakedownTarget {
	id: string;
	storeId: string;
}

export function postTakedownKind(): SubjectKind {
	return SubjectKind.POST;
}

export function productTakedownKind(): SubjectKind {
	return SubjectKind.PRODUCT;
}

export function validateTakedown(
	form: TakedownForm,
	kind: SubjectKind = SubjectKind.POST,
): string | undefined {
	if (!categoriesForSubjectKinds([kind]).includes(form.category)) {
		return "請選擇類別。";
	}
	if (!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)) {
		return "請選擇嚴重度。";
	}
	const statement = trimGoSpace(form.statement);
	if (statement.length === 0) return "請填寫給賣家的理由。";
	if (goTrimmedRuneCount(statement) > STATEMENT_MAX_LENGTH) {
		return `給賣家的理由最多 ${STATEMENT_MAX_LENGTH} 字。`;
	}
	const note = trimGoSpace(form.note);
	if (note.length === 0) return "請填寫內部註記。";
	if (goTrimmedRuneCount(note) > NOTE_MAX_LENGTH) {
		return `內部註記最多 ${NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function takedownRequestKey(
	content: TakedownTarget,
	form: TakedownForm,
	version: TakedownContentVersion,
): string {
	return JSON.stringify([
		content.storeId,
		content.id,
		form.category,
		form.severity,
		trimGoSpace(form.statement),
		trimGoSpace(form.note),
		version.contentIdentity,
		version.selection.none,
		[...version.selection.ids].sort(),
	]);
}

export function buildTakedown(
	requestId: string,
	content: TakedownTarget,
	form: TakedownForm,
	version: TakedownContentVersion,
	kind: SubjectKind = SubjectKind.POST,
): MessageInitShape<typeof CreateMeasureRequestSchema> {
	const invalid = validateTakedown(form, kind);
	if (invalid) throw new ShownError(invalid);
	if (version.hasImages && !hasImageChoice(version.selection)) {
		throw new ShownError(IMAGE_CHOICE_REQUIRED_TEXT);
	}
	return {
		requestId,
		subject: { case: "storeId" as const, value: content.storeId },
		statement: trimGoSpace(form.statement),
		note: trimGoSpace(form.note),
		measure: {
			case: "contentTakedown",
			value: {
				contents: [
					{
						content: { kind, id: content.id },
						contentIdentity: version.contentIdentity,
						...(version.hasImages
							? { violatingImages: violatingImagesValue(version.selection) }
							: {}),
					},
				],
				violation: {
					finding: {
						category: form.category,
						severity: form.severity,
						sourceAuthorityOrderIds: [],
					},
					citedFindingIds: [],
				},
			},
		},
	};
}

export function isTakedownAlreadyActive(caught: unknown): boolean {
	const decision = classifyError(factsFromError(ConnectError.from(caught)));
	return (
		decision.action === "reason" &&
		decision.reason === ErrorReason.CONTENT_TAKEDOWN_ACTIVE
	);
}
