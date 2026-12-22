// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import type { AgentTranscript } from "./conversations";
import {
	acceptedEvent,
	finishedEvent,
	snapshotResponse,
	submitTurnResponse,
	turnResultEvent,
} from "./testing/watch-events";
import type { ProcurementSnapshot } from "./types";
import {
	initialState,
	restoredStateFrom,
	useProcurementSession,
} from "./useProcurementSession";

describe("justCompletedTurnId", () => {
	it("initialState() 預設為 null（全新對話，尚未有任何一輪完成）", () => {
		expect(initialState().justCompletedTurnId).toBeNull();
	});

	it("restoredStateFrom 不寫入 justCompletedTurnId，reload path 維持 null（歷史 turn 不得被標成「剛完成」）", () => {
		const transcript: AgentTranscript = {
			conversationId: "018f3b2e-7c1a-7d4e-9a51-2b6c8d9e0f01",
			requestId: "req-1",
			status: "CLARIFYING",
			title: "測試對話",
			records: [
				{
					id: "req-1-buyer",
					role: "buyer",
					text: "我要買帆布袋",
					createdAt: "2026-08-23T00:00:00Z",
				},
				{
					id: "req-1-assistant",
					role: "assistant",
					text: "好的，請問數量？",
					createdAt: "2026-08-23T00:00:01Z",
				},
			],
		};
		const snapshot: ProcurementSnapshot = {
			requestId: "req-1",
			revisionId: "rev-1",
			status: "CLARIFYING",
			slots: {},
			missingRequired: ["quantity"],
			runs: [],
			activeRunId: "",
			openConfirmation: null,
			pendingQuestion: null,
			publishedPublication: null,
			buyerCurrencyCode: "TWD",
		};

		const restored = restoredStateFrom(transcript, snapshot);

		expect(restored).not.toHaveProperty("justCompletedTurnId");

		const merged = { ...initialState(), ...restored };
		expect(merged.justCompletedTurnId).toBeNull();
	});
});

const rpc = vi.hoisted(() => ({
	handlers: {} as Record<string, (request: never) => unknown>,
}));

vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({
		status: "signedIn",
		activeRole: "buyer",
		identity: { accountId: "1001" },
	}),
}));

vi.mock("@/lib/connect/procurement", async () => {
	const { fakeProcurementClient } = await import("./testing/fake-procurement");
	const client = () => fakeProcurementClient(rpc.handlers);
	return {
		buyerProcurementClient: client,
		buyerProcurementStreamClient: client,
	};
});

vi.mock("@/lib/i18n/ui-text", async () => {
	const { uiTextStub } = await import("./testing/fake-procurement");
	return uiTextStub;
});

function renderProcurementSession() {
	const queryClient = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	function wrapper({ children }: { children: ReactNode }) {
		return createElement(
			QueryClientProvider,
			{ client: queryClient },
			children,
		);
	}
	return renderHook(() => useProcurementSession(null, null), { wrapper });
}

describe("applyTurnResult 寫入 justCompletedTurnId（renderHook）", () => {
	it("WatchRun 帶回 turn_result：justCompletedTurnId 指到新 assistant turn，pendingTurn 回到 false，即時步驟清空", async () => {
		const submit = vi.fn(() => submitTurnResponse());
		rpc.handlers.submitTurn = submit;
		rpc.handlers.watchRun = () => [
			acceptedEvent("c1"),
			turnResultEvent("c2", {
				reply: "好的，我幫您確認一下數量。",
				steps: [
					{
						code: "UNDERSTAND_INPUT",
						status: 4,
						text: "TERMINAL_ONLY_STEP_SENTINEL",
					},
				],
			}),
			finishedEvent("c3"),
		];
		rpc.handlers.getSnapshot = () => snapshotResponse();

		const { result } = renderProcurementSession();
		expect(result.current.justCompletedTurnId).toBeNull();

		await act(async () => {
			await result.current.submitTurn("我要買帆布袋", "client-req-1");
		});

		await waitFor(() => {
			expect(result.current.justCompletedTurnId).toBe("client-req-1-assistant");
		});
		expect(result.current.pendingTurn).toBe(false);
		const assistantTurn = result.current.turns.find(
			(turn) => turn.id === "client-req-1-assistant",
		);
		expect(assistantTurn).toMatchObject({
			role: "assistant",
			text: "好的，我幫您確認一下數量。",
		});
		expect(assistantTurn).not.toHaveProperty("steps");
		expect(result.current.liveSteps).toEqual([]);
		expect(result.current.liveActivity).toEqual([]);
		expect(submit).toHaveBeenCalledTimes(1);
	});
});
