import { createClient } from "@connectrpc/connect";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ModerationAppService } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { authedTransport } from "@/lib/connect/transport";

export interface SubmitReportInput {
	target: { kind: SubjectKind; id: string };
	category: PolicyCategory;
	description: string;
	requestId: string;
	orderNo?: string;
	evidenceStagedTokens?: string[];
}

export function submitReport(input: SubmitReportInput) {
	return createClient(ModerationAppService, authedTransport()).submitReport(
		input,
	);
}

export function listMyReports(pageToken: string) {
	return createClient(ModerationAppService, authedTransport()).listMyReports({
		pageToken,
	});
}

export function getMyReport(reportId: string) {
	return createClient(ModerationAppService, authedTransport()).getMyReport({
		reportId,
	});
}

export function addReportSupplement(input: {
	reportId: string;
	category: PolicyCategory;
	description: string;
	evidenceStagedTokens: string[];
	requestId: string;
}) {
	return createClient(
		ModerationAppService,
		authedTransport(),
	).addReportSupplement(input);
}

export type CommunityReportTarget = {
	kind: "review" | "chatMessage";
	id: string;
};

const TARGET_KIND = {
	review: SubjectKind.REVIEW,
	chatMessage: SubjectKind.CHAT_MESSAGE,
} as const;

export function submitCommunityReport(input: {
	target: CommunityReportTarget;
	category: PolicyCategory;
	description: string;
	requestId: string;
}) {
	return submitReport({
		target: { kind: TARGET_KIND[input.target.kind], id: input.target.id },
		category: input.category,
		description: input.description,
		requestId: input.requestId,
	});
}
