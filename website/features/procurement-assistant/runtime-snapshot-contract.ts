import {
	CancelDisposition,
	type GetRuntimeSnapshotResponse,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	commonUnknown,
	procurementCancelDisposition,
} from "@hawkr/ui-text/keys";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import type { BuyerQuoteAcceptanceResponse } from "./buyer-quote-contract";
import {
	openConfirmationFromProto,
	publishedRfqFromProto,
	requestStatusCode,
	runViewFromProto,
} from "./proto-map";
import type {
	ProcurementRequestStatus,
	ProcurementRunView,
	ProcurementSnapshot,
	PublishedRfqPublication,
} from "./types";

export interface RuntimeSnapshot {
	conversationId: string;
	requestId: string;
	status: ProcurementRequestStatus;
	title: string;
	runs: ProcurementRunView[];
	activeRunId: string;
	openConfirmation: ProcurementSnapshot["openConfirmation"];

	publication: PublishedRfqPublication | null;
}

export function runtimeSnapshotFromProto(
	res: GetRuntimeSnapshotResponse,
): RuntimeSnapshot {
	return {
		conversationId: res.conversationId,
		requestId: res.requestId,
		status: requestStatusCode(res.status),
		title: res.title,
		runs: res.runs.map(runViewFromProto),
		activeRunId: res.activeRunId,
		openConfirmation: openConfirmationFromProto(res.openConfirmation),
		publication: publishedRfqFromProto(res.publishedRfq),
	};
}

export function hasLiveRun(snapshot: RuntimeSnapshot): boolean {
	return snapshot.runs.some((run) => !run.terminal);
}

export interface CancellableRun {
	runId: string;
}

export function selectCancellableRun(
	snapshot: RuntimeSnapshot,
): CancellableRun | null {
	if (!snapshot.activeRunId) return null;
	const row = snapshot.runs.find((run) => run.runId === snapshot.activeRunId);
	if (!row || row.terminal) return null;
	return { runId: row.runId };
}

export const RUN_CANCEL_DISPOSITIONS = [
	"REQUESTED",
	"ALREADY_CANCELLED",
	"ALREADY_TERMINAL",
	"TOO_LATE",
] as const;

export type RunCancelDisposition = (typeof RUN_CANCEL_DISPOSITIONS)[number];

const PROTO_CANCEL_DISPOSITION: Record<
	RunCancelDisposition,
	CancelDisposition
> = {
	REQUESTED: CancelDisposition.REQUESTED,
	ALREADY_CANCELLED: CancelDisposition.ALREADY_CANCELLED,
	ALREADY_TERMINAL: CancelDisposition.ALREADY_TERMINAL,
	TOO_LATE: CancelDisposition.TOO_LATE,
};

export function runCancelCopy(
	ut: UiText,
	disposition: RunCancelDisposition,
): string {
	return (
		optionalText(
			ut,
			procurementCancelDisposition(PROTO_CANCEL_DISPOSITION[disposition]),
		) ?? ut(commonUnknown())
	);
}

export type RfqProgressStepKey =
	| "SNAPSHOT_CONFIRMED"
	| "PUBLISHED"
	| "AWAITING_QUOTES"
	| "BUYER_ACCEPTANCE"
	| "ORDER_CREATED"
	| "PAYMENT_SETTLED";

export type RfqProgressStepState = "done" | "current" | "pending" | "failed";

export interface RfqProgressStep {
	key: RfqProgressStepKey;
	label: string;
	state: RfqProgressStepState;

	at: string;
}

const PROGRESS_LABELS: Record<RfqProgressStepKey, string> = {
	SNAPSHOT_CONFIRMED: "已確認 RFQ 快照",
	PUBLISHED: "已發布詢價",
	AWAITING_QUOTES: "等待供應商正式回價",
	BUYER_ACCEPTANCE: "買家比較並接受指定報價版本",
	ORDER_CREATED: "建立待付款訂單",
	PAYMENT_SETTLED: "付款成功後正式成立",
};

export interface RfqProgressInput {
	publication: PublishedRfqPublication | null;

	responseCount: number | null;

	acceptance: BuyerQuoteAcceptanceResponse | null;
}

function step(
	key: RfqProgressStepKey,
	state: RfqProgressStepState,
	at = "",
): RfqProgressStep {
	return { key, label: PROGRESS_LABELS[key], state, at };
}

export function deriveRfqProgress(input: RfqProgressInput): RfqProgressStep[] {
	const { publication, responseCount, acceptance } = input;
	if (!publication) {
		return [
			step("SNAPSHOT_CONFIRMED", "current"),
			step("PUBLISHED", "pending"),
			step("AWAITING_QUOTES", "pending"),
			step("BUYER_ACCEPTANCE", "pending"),
			step("ORDER_CREATED", "pending"),
			step("PAYMENT_SETTLED", "pending"),
		];
	}

	const confirmed = step("SNAPSHOT_CONFIRMED", "done");
	const published = step("PUBLISHED", "done", publication.publishedAt);
	const hasQuotes = responseCount !== null && responseCount > 0;

	if (!acceptance) {
		return [
			confirmed,
			published,
			step("AWAITING_QUOTES", hasQuotes ? "done" : "current"),
			step("BUYER_ACCEPTANCE", hasQuotes ? "current" : "pending"),
			step("ORDER_CREATED", "pending"),
			step("PAYMENT_SETTLED", "pending"),
		];
	}

	const orderState: RfqProgressStepState =
		acceptance.orderProvisioningState === "ORDER_CREATED"
			? "done"
			: acceptance.orderProvisioningState === "ORDER_FAILED"
				? "failed"
				: "current";
	return [
		confirmed,
		published,
		step("AWAITING_QUOTES", "done"),
		step("BUYER_ACCEPTANCE", "done", acceptance.acceptedAt),
		step("ORDER_CREATED", orderState),
		step("PAYMENT_SETTLED", "pending"),
	];
}
