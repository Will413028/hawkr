import { countyByCode, townByCode } from "@hawkr/twaddr/lookup";
import type {
	DeliveryArea,
	ProcurementCandidate,
	ProcurementCandidateSearch,
	ProcurementSlots,
	ProcurementSnapshot,
} from "@/features/procurement-assistant/types";
import { defaultLocale, messagesFor } from "@/lib/intl/config";
import type { ClarifyQuestion, ProcurementStage } from "./types";

export interface TurnSubmissionIdentity {
	clientRequestId: string;
	message: string;
}

export function prepareTurnSubmission(
	previous: TurnSubmissionIdentity | null,
	message: string,
	createId: () => string,
): TurnSubmissionIdentity {
	const normalizedMessage = message.trim();
	if (previous?.message === normalizedMessage) return previous;
	return {
		clientRequestId: createId(),
		message: normalizedMessage,
	};
}

export function shouldAutofocusHandoff(
	matchMedia:
		| ((query: string) => Pick<MediaQueryList, "matches">)
		| null
		| undefined,
): boolean {
	return matchMedia?.("(min-width: 768px)").matches === true;
}

export interface AgentEntrySignals {
	conversationId?: string | null;
	initialRequestId?: string | null;
	initialConversationId?: string | null;
	sessionConversationId?: string | null;
	restoredSummary?: string | null;
	turnCount: number;
	stage: ProcurementStage;
}

export function shouldShowAgentEntry({
	conversationId,
	initialRequestId,
	initialConversationId,
	sessionConversationId,
	restoredSummary,
	turnCount,
	stage,
}: AgentEntrySignals): boolean {
	return (
		!conversationId &&
		!initialRequestId &&
		!initialConversationId &&
		!sessionConversationId &&
		!restoredSummary &&
		turnCount === 0 &&
		stage === "clarifying"
	);
}

const SLOT_LABELS: Record<keyof ProcurementSlots, string> = {
	item: "品項",
	itemResolution: "品項分類",
	quantity: "數量",
	unit: "單位",
	spec: messagesFor(defaultLocale).procurementAssistant.specLabel,
	referenceImages:
		messagesFor(defaultLocale).procurementAssistant.referenceImagesLabel,
	budgetPerUnit: "單價預算",
	deliveryArea:
		messagesFor(defaultLocale).procurementAssistant.deliveryAreaLabel,
	deliveryDate: "到貨日期",
};

const SNAKE_CASE_ALIASES: Record<string, keyof ProcurementSlots> = {
	budget_per_unit: "budgetPerUnit",
	delivery_address: "deliveryArea",
	delivery_date: "deliveryDate",
};

export function deliveryAreaText(area: DeliveryArea | undefined): string {
	if (!area) return "";
	const town = townByCode(area.locality);
	if (town) return `${town.countyName}${town.name}`;
	return countyByCode(area.administrativeArea)?.name ?? "";
}

export function slotLabel(key: string): string {
	const camelKey = (SNAKE_CASE_ALIASES[key] ?? key) as keyof ProcurementSlots;
	return SLOT_LABELS[camelKey] ?? key;
}

export function hasProcurementResults(state: {
	stage: ProcurementStage;
	candidateSet: unknown | null;
	publishedPublication: unknown | null;
}): boolean {
	return Boolean(
		(state.stage === "candidates" && state.candidateSet) ||
			state.publishedPublication,
	);
}

export function deriveStageFromStatus(
	status: ProcurementSnapshot["status"],
): ProcurementStage {
	return status === "CLARIFYING" ? "clarifying" : "ready";
}

export function isTerminalCandidateStatus(
	status: ProcurementCandidateSearch["status"],
): boolean {
	return (
		status === "SUCCEEDED" || status === "FAILED" || status === "CANCELLED"
	);
}

export function applyOptimisticSelection(
	candidates: ProcurementCandidate[],
	candidateId: string,
	selected: boolean,
): ProcurementCandidate[] {
	return candidates.map((candidate) =>
		candidate.candidateId === candidateId
			? { ...candidate, selected }
			: candidate,
	);
}

export function deriveSelectedCandidateIds(
	candidates: ProcurementCandidate[],
): string[] {
	return candidates.filter((c) => c.selected).map((c) => c.candidateId);
}

export function questionHasUnitOptions(
	question: Pick<ClarifyQuestion, "unitOptions"> | null | undefined,
): boolean {
	return Boolean(question?.unitOptions?.length);
}
