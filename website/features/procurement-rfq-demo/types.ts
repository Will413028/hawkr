export type DemoStep = "buyer-offer" | "seller-inbox" | "buyer-confirm";

export type SellerDecision = "pending" | "accepted" | "disputed" | "declined";

export interface DemoRequirement {
	requestId: string;
	revisionId: string;
	item: string | null;
	quantity: number | null;
	unit: string | null;
	packaging: string | null;
	deliveryCity: string | null;
	deliveryDate: string | null;

	budgetPerUnit: number | null;
}

export interface DemoCandidate {
	candidateId: string;
	displayName: string;
	matchedFactCount: number;
	unverifiableFactCount: number;
}

export interface DemoQuoteTotalRange {
	lower: number;
	upper: number;
	quantity: string;
	quantityUnit: string;
}

export interface DemoBuyerOffer {
	idealUnitPrice: number;
	minUnitPrice: number;
	maxUnitPrice: number;

	revisionId: string;
	confirmedAt: string;
}

export interface DemoSellerResponse {
	decision: SellerDecision;

	counterUnitPrice: number | null;
	note: string;
	respondedAt: string | null;
}

export interface DemoContext {
	requirement: DemoRequirement;

	candidates: DemoCandidate[];

	candidatesUnavailableReason: string | null;
	quoteTotalRange: DemoQuoteTotalRange | null;
}
