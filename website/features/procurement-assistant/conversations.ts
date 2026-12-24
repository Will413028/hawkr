import { Code, ConnectError } from "@connectrpc/connect";
import {
	CancelDisposition,
	ConversationRole,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { buyerProcurementClient } from "@/lib/connect/procurement";
import {
	recordedFromProto,
	requestStatusCode,
	runStatusCode,
	timestampIso,
} from "./proto-map";
import type { RunCancelDisposition } from "./runtime-snapshot-contract";
import type { ProcurementRunStatus, RecordedField } from "./types";

export interface AgentConversationSummary {
	conversationId: string;
	title: string;
	lastMessagePreview: string;

	updatedAt: string;
}

export interface AgentConversationPage {
	records: AgentConversationSummary[];
	hasMore: boolean;

	nextCursorId: string | null;

	available: boolean;
}

export interface AgentTranscriptMessage {
	id: string;
	role: "buyer" | "assistant";
	text: string;

	recordedThisTurn?: RecordedField[];
	createdAt: string;
}

export interface AgentTranscript {
	conversationId: string;
	requestId: string;
	status: string;
	title: string;
	records: AgentTranscriptMessage[];
}

const MAX_PAGE_SIZE = 50;

export async function fetchAgentConversations(params?: {
	cursorId?: string;
	pageSize?: number;
}): Promise<AgentConversationPage> {
	const res = await buyerProcurementClient().listConversations({
		pageSize: params?.pageSize ?? MAX_PAGE_SIZE,
		pageToken: params?.cursorId ?? "",
	});
	return {
		records: res.conversations.map((c) => ({
			conversationId: c.id,
			title: c.title,
			lastMessagePreview: c.lastMessagePreview,
			updatedAt: timestampIso(c.updateTime),
		})),
		hasMore: res.nextPageToken !== "",
		nextCursorId: res.nextPageToken === "" ? null : res.nextPageToken,
		available: true,
	};
}

export async function fetchAgentTranscript(
	conversationId: string,
): Promise<AgentTranscript> {
	const res = await buyerProcurementClient().getConversationMessages({
		conversationId,
	});
	return {
		conversationId: res.conversationId || conversationId,
		requestId: res.requestId,
		status: requestStatusCode(res.status),
		title: res.title,
		records: res.messages.map((m) => {
			const recorded = recordedFromProto(m.recordedThisTurn);
			return {
				id: m.id || crypto.randomUUID(),
				role: m.role === ConversationRole.USER ? "buyer" : "assistant",
				text: m.text,
				recordedThisTurn: recorded.length > 0 ? recorded : undefined,
				createdAt: timestampIso(m.createTime),
			};
		}),
	};
}

export async function renameAgentConversation(
	conversationId: string,
	title: string,
): Promise<void> {
	await buyerProcurementClient().renameConversation({
		conversationId,
		title,
		clientRequestId: crypto.randomUUID(),
	});
}

export async function deleteAgentConversation(
	conversationId: string,
): Promise<void> {
	try {
		await buyerProcurementClient().deleteConversation({
			conversationId,
			clientRequestId: crypto.randomUUID(),
		});
	} catch (err) {
		if (ConnectError.from(err).code !== Code.NotFound) throw err;
	}
}

export interface ProcurementRunCancelResult {
	runId: string;
	runStatus: ProcurementRunStatus;

	disposition: RunCancelDisposition | null;
}

const DISPOSITION_CODE: Partial<
	Record<CancelDisposition, RunCancelDisposition>
> = {
	[CancelDisposition.REQUESTED]: "REQUESTED",
	[CancelDisposition.ALREADY_CANCELLED]: "ALREADY_CANCELLED",
	[CancelDisposition.ALREADY_TERMINAL]: "ALREADY_TERMINAL",
	[CancelDisposition.TOO_LATE]: "TOO_LATE",
};

export async function cancelProcurementRun(
	runId: string,
): Promise<ProcurementRunCancelResult> {
	const res = await buyerProcurementClient().cancelRun({ runId });
	return {
		runId: res.runId,
		runStatus: runStatusCode(res.runStatus),
		disposition: DISPOSITION_CODE[res.cancelDisposition] ?? null,
	};
}
