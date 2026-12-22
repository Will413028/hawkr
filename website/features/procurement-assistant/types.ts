import type { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import type {
	RejectionReason,
	RunFailureReason,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import type { PublicNarrativeBlock } from "./narrative";
import type { AttachedImage } from "./reference-images";

export type ProcurementStage =
	| "clarifying"
	| "ready"
	| "searching"
	| "candidates";

export interface RecordedField {
	key: string;
	label: string;
	value: string;
}

export interface RejectedField {
	key: string;
	reason: RejectionReason;
}

export interface ClarifyQuestion {
	slotKey: string;
	prompt: string;
	options: Array<{ optionId: string; label: string }>;
	unitOptions?: Array<{ optionId: string; label: string }>;
	allowFreeText: boolean;
	canSkip: boolean;
}

export interface CropDisambiguationOption {
	optionId: string;
	label: string;
}

export interface CropDisambiguation {
	prompt: string;
	options: CropDisambiguationOption[];
}

export interface ProcurementChatTurn {
	id: string;
	role: "buyer" | "assistant";
	text: string;
	blocks?: PublicNarrativeBlock[];
	recordedThisTurn?: RecordedField[];
	rejectedThisTurn?: RejectedField[];
	createdAt: number;
}

export interface ProcurementItemResolution {
	kind: "CATEGORY_CONFIRMED" | "BUYER_DESCRIBED";
	label?: string;

	displayValue: string;
}

export interface DeliveryArea {
	regionCode: string;
	administrativeArea: string;
	locality: string;
}

export interface ProcurementSlots {
	item?: string;
	quantity?: number;
	unit?: Unit;
	spec?: string;
	referenceImages?: AttachedImage[];
	budgetPerUnit?: number;
	deliveryArea?: DeliveryArea;

	deliveryDate?: string;
	itemResolution?: ProcurementItemResolution;
}

export type ProcurementRequestStatus =
	| "CLARIFYING"
	| "REQUIREMENT_READY"
	| "MATCHING";

export type ProcurementRunStatus =
	| "QUEUED"
	| "RUNNING"
	| "WAITING_FOR_INPUT"
	| "CANCEL_REQUESTED"
	| "SUCCEEDED"
	| "FAILED"
	| "CANCELLED";

export interface ProcurementCandidate {
	candidateId: string;

	displayName: string;
	matchedFacts: Array<{ key: string; label: string }>;
	unverifiableFacts: Array<{ key: string; description: string }>;

	factsAsOf: string;
	selected: boolean;
	storeId?: string;
	storeCode?: string;
	logoUrl?: string;
}

export interface ProcurementCandidateSearch {
	requestId: string;
	runId: string;
	candidateSetId: string;
	status: ProcurementRunStatus;

	failureReason: RunFailureReason;
	candidates: ProcurementCandidate[];
}

export interface ProcurementInterrupt {
	interruptId: string;

	reason: string;
}

export interface PublishedRfqPublication {
	publicationId: string;
	version: string;

	publishedAt: string;
	recipientCount: number;
	queuedCount: number;

	sellerFacingHash: string;
}

export interface ProcurementRunView {
	runId: string;
	runType: "TURN" | "CANDIDATE_SEARCH" | "CLARIFICATION_RESUME";
	status: ProcurementRunStatus;
	terminal: boolean;
}

export interface ProcurementSnapshot {
	requestId: string;
	revisionId: string;
	status: ProcurementRequestStatus;
	slots: ProcurementSlots;
	missingRequired: string[];
	runs: ProcurementRunView[];
	activeRunId: string;
	openConfirmation:
		| (ProcurementInterrupt & {
				question: ClarifyQuestion | null;

				processing: boolean;
		  })
		| null;
	publishedPublication: PublishedRfqPublication | null;
	buyerCurrencyCode: string;
	pendingQuestion: ClarifyQuestion | null;
}

export interface ProcurementTurnResult {
	requestId: string;
	revisionId: string;
	conversationId?: string;
	runId?: string;
	slots: ProcurementSlots;
	rejected: RejectedField[];
	missingRequired: string[];
	reply: string;
	blocks?: PublicNarrativeBlock[];
	textFallback?: string;
	question: ClarifyQuestion | null;
	recordedThisTurn: RecordedField[];
	interrupt: ProcurementInterrupt | null;
}
