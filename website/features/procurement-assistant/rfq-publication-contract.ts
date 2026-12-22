import type {
	ExecuteRfqPublicationResponse,
	PreviewRfqPublicationResponse,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { timestampIso } from "./proto-map";

export function publicationAudienceIdentityOf(
	candidateSetId: string,
	candidateIds: readonly string[],
): string {
	return JSON.stringify([candidateSetId, [...candidateIds]]);
}

export interface RfqPublicationPreviewCommand {
	clientRequestId: string;
	expectedRevisionId: string;
	buyerRequestedRange: {
		lowerBoundAmount: string;
		upperBoundAmount: string;
	};
	buyerNote: string;
	exactMatchRequired: boolean;
	candidateSetId: string;

	selectedCandidateIds: string[];

	responseDeadline?: string;
}

export interface RfqPublicationApproval {
	approvalId: string;
	approvalVersion: string;
	audienceHash: string;
	sellerFacingPayloadHash: string;

	expiresAt: string;
	recipientCount: number;
}

export function approvalFromProto(
	res: PreviewRfqPublicationResponse,
): RfqPublicationApproval | null {
	if (!res.approvalId || !res.approvalVersion || !res.sellerFacingPayloadHash)
		return null;
	return {
		approvalId: res.approvalId,
		approvalVersion: res.approvalVersion,
		audienceHash: res.audienceHash,
		sellerFacingPayloadHash: res.sellerFacingPayloadHash,
		expiresAt: timestampIso(res.expireTime),
		recipientCount: res.recipientCount,
	};
}

export interface RfqPublicationExecuteCommand {
	clientRequestId: string;
	expectedRevisionId: string;
	approval: RfqPublicationApproval;
}

export interface RfqPublicationResult {
	publicationId: string;
	publicationVersion: string;
	audienceHash: string;

	sellerFacingPayloadHash: string;
	publishedAt: string;
	replayed: boolean;
}

export function publicationResultFromProto(
	res: ExecuteRfqPublicationResponse,
): RfqPublicationResult | null {
	if (!res.publicationId || !res.publicationVersion) return null;
	return {
		publicationId: res.publicationId,
		publicationVersion: res.publicationVersion,
		audienceHash: res.audienceHash,
		sellerFacingPayloadHash: res.sellerFacingPayloadHash,
		publishedAt: timestampIso(res.publishTime),
		replayed: res.replayed,
	};
}
