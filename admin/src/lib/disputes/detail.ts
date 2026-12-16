export const EVIDENCE_TYPE_BUYER = "8601";
export const EVIDENCE_TYPE_SELLER_INSPECTION = "8602";

export const APPEAL_EVENT_SUBMITTED = "APPEAL_SUBMITTED";

export interface EvidencePhoto {
	assetId: string;

	imageKey: string;

	imageUrl: string;
	evidenceType: string;
	createdAt: string;
}

export interface CaseItem {
	orderItemId: string;
	skuId: string;

	skuName: string;
	quantity: string;
	originalPrice: string;
	actualPayAmount: string;
	imageKey: string;
	imageUrl: string;
}

export interface CaseDetail {
	caseNo: string;
	orderNo: string;

	buyerId: string;
	storeId: string;
	status: string;
	appealState: string;
	refundableAmount: string;
	items: CaseItem[];
	evidence: EvidencePhoto[];

	shipmentPhotoKeys: string[] | null;
}

export interface TimelineEntry {
	eventType: string;
	label: string;
	timestamp: string;
	description: string;
}

export interface Decision {
	outcome: string;
	refundAmount: string;
	reason: string;
	decidedAt: string;
}

export interface Arbitration {
	state: string;
	timeline: TimelineEntry[];
	decision?: Decision;
}

export interface AdminContext {
	decidedByAdminId?: string;
	buyerAppealReason: string;
	buyerAppealDescription: string;
	sellerRejectReason: string;
	sellerRejectMessage: string;
	buyerName: string;

	avatarKey: string;
	avatarUrl: string;
	sellerName: string;

	logoKey: string;
	logoUrl: string;
}

export interface DisputeDetail {
	caseDetail: CaseDetail;
	arbitration: Arbitration;
	adminContext: AdminContext;
}

export function selectAppealSubmittedAt(
	arbitration: Arbitration | undefined,
): string {
	return (
		arbitration?.timeline?.find((e) => e.eventType === APPEAL_EVENT_SUBMITTED)
			?.timestamp ?? ""
	);
}

export interface DisputePhotoKeys {
	buyerOriginal: string[];
	buyerAppeal: string[];
	sellerInspection: string[];
	sellerShipment: string[];
}

export function selectDisputePhotoKeys(
	caseDetail: CaseDetail | undefined,
	appealSubmittedAt: string,
): DisputePhotoKeys {
	const evidence = caseDetail?.evidence ?? [];
	const keysOf = (list: EvidencePhoto[]) =>
		list.map((e) => e.imageKey).filter((key): key is string => Boolean(key));
	const buyerEvidence = evidence.filter(
		(e) => e.evidenceType === EVIDENCE_TYPE_BUYER,
	);

	return {
		buyerOriginal: keysOf(
			buyerEvidence.filter(
				(e) => !appealSubmittedAt || e.createdAt < appealSubmittedAt,
			),
		),
		buyerAppeal: appealSubmittedAt
			? keysOf(buyerEvidence.filter((e) => e.createdAt >= appealSubmittedAt))
			: [],
		sellerInspection: keysOf(
			evidence.filter(
				(e) => e.evidenceType === EVIDENCE_TYPE_SELLER_INSPECTION,
			),
		),
		sellerShipment: (caseDetail?.shipmentPhotoKeys ?? []).filter(Boolean),
	};
}
