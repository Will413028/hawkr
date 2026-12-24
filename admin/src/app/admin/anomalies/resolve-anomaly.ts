import type {
	Payment,
	PaymentMovement,
	PaymentRefund,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import {
	PaymentAnomalyKind,
	PaymentAnomalyOutcome,
	PaymentAnomalyResolutionReason,
	PaymentMovementStatus,
	PaymentRefundStatus,
	PaymentStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { paymentPaymentAnomalyResolutionReason } from "@hawkr/ui-text/keys";
import { staffTextOrUnknown } from "@/lib/ui-text";

export type ResolveSlot = "payment" | "refund" | "movement";

export const TARGET_NOUN: Readonly<Record<ResolveSlot, string>> = {
	payment: "付款",
	refund: "退款",
	movement: "轉帳或收回",
};

const KIND_OF_SLOT: Readonly<Record<ResolveSlot, PaymentAnomalyKind>> = {
	payment: PaymentAnomalyKind.PAYMENT,
	refund: PaymentAnomalyKind.REFUND,
	movement: PaymentAnomalyKind.MOVEMENT,
};

export interface ResolveTarget {
	slot: ResolveSlot;

	id: string;
	attemptId?: string;
}

export type ResolveOutcomeKey = "" | "succeeded" | "failed";

export interface ResolveDraft {
	outcome: ResolveOutcomeKey;
	evidence: string;

	reason: PaymentAnomalyResolutionReason;
	note: string;
}

export const EMPTY_RESOLVE_DRAFT: ResolveDraft = {
	outcome: "",
	evidence: "",
	reason: PaymentAnomalyResolutionReason.UNSPECIFIED,
	note: "",
};

export const NOTE_MAX_RUNES = 255;

export type ResolveInvalid =
	| "outcome"
	| "evidence"
	| "reason"
	| "note"
	| "noteTooLong";

export function reasonOptions(
	outcome: ResolveOutcomeKey,
): PaymentAnomalyResolutionReason[] {
	const R = PaymentAnomalyResolutionReason;
	return [
		...(outcome !== "failed" ? [R.PROVIDER_EXECUTED_NOT_RECORDED] : []),
		...(outcome !== "succeeded" ? [R.PROVIDER_NOT_EXECUTED] : []),
		R.DUPLICATE,
		R.OTHER,
	];
}

export function reasonText(reason: PaymentAnomalyResolutionReason): string {
	return staffTextOrUnknown(paymentPaymentAnomalyResolutionReason(reason));
}

export const RESOLVE_INVALID_TEXT: Readonly<Record<ResolveInvalid, string>> = {
	outcome: "請選擇核對的結果。",
	evidence: "結案成功要填金流商的物件 ID。",
	reason: "請選擇結案原因。",
	note: "請填寫說明。",
	noteTooLong: `說明最多 ${NOTE_MAX_RUNES} 字。`,
};

export function paymentResolveTargets(p: Payment): ResolveTarget[] {
	return p.status === PaymentStatus.ANOMALY
		? [{ slot: "payment", id: p.id }]
		: [];
}

export function movementResolveTargets(m: PaymentMovement): ResolveTarget[] {
	return m.status === PaymentMovementStatus.ANOMALY
		? [{ slot: "movement", id: m.id }]
		: [];
}

export function refundResolveTargets(r: PaymentRefund): ResolveTarget[] {
	return r.status === PaymentRefundStatus.ANOMALY
		? [{ slot: "refund", id: r.id, attemptId: r.currentAttemptId }]
		: [];
}

export function validateResolveDraft(
	draft: ResolveDraft,
): ResolveInvalid | null {
	if (draft.outcome === "") return "outcome";
	if (draft.outcome === "succeeded" && draft.evidence.trim() === "") {
		return "evidence";
	}
	if (!reasonOptions(draft.outcome).includes(draft.reason)) return "reason";
	const noteLength = goTrimmedRuneCount(draft.note);
	if (noteLength === 0) return "note";
	if (noteLength > NOTE_MAX_RUNES) return "noteTooLong";
	return null;
}

const OUTCOME_OF_KEY: Readonly<
	Record<"succeeded" | "failed", PaymentAnomalyOutcome>
> = {
	succeeded: PaymentAnomalyOutcome.SUCCEEDED,
	failed: PaymentAnomalyOutcome.FAILED,
};

export function resolveAnomalyRequest(
	target: ResolveTarget,
	draft: ResolveDraft,
) {
	if (draft.outcome === "") throw new Error("結案前要先選結果");
	return {
		kind: KIND_OF_SLOT[target.slot],
		id: target.id,
		...(target.attemptId ? { attemptId: target.attemptId } : {}),
		outcome: OUTCOME_OF_KEY[draft.outcome],
		evidence: draft.outcome === "succeeded" ? draft.evidence.trim() : "",
		reason: draft.reason,
		note: trimGoSpace(draft.note),
	};
}
