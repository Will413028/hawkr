// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	GetSnapshotResponseSchema,
	RequestStatus,
	RunStatus,
	SlotKey,
	SubmitAnswerResponseSchema,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import {
	acceptedEvent,
	finishedEvent,
	submitTurnResponse,
	turnResultEvent,
} from "./testing/watch-events";
import { useProcurementSession } from "./useProcurementSession";

const { rpc } = vi.hoisted(() => ({
	rpc: { handlers: {} as Record<string, (request: never) => unknown> },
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

vi.mock("@/lib/feedback/toast", () => ({
	toast: { error: vi.fn(), success: vi.fn() },
}));

function wrapper({ children }: { children: ReactNode }) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	return createElement(QueryClientProvider, { client }, children);
}

describe("在詢價草稿變更收件地址", () => {
	async function arriveAtCandidates(snapshot: Record<string, unknown>) {
		rpc.handlers.getSnapshot = () =>
			create(GetSnapshotResponseSchema, {
				requestId: "req-1",
				revisionId: "rev-1",
				status: RequestStatus.MATCHING,
				...snapshot,
			});
		rpc.handlers.startCandidateSearch = () => ({
			requestId: "req-1",
			runId: "run-1",
		});
		rpc.handlers.getCandidateSearch = () => ({
			requestId: "req-1",
			runId: "run-1",
			candidateSetId: "set-1",
			status: RunStatus.SUCCEEDED,
		});
		const hook = renderHook(() => useProcurementSession("req-1", null), {
			wrapper,
		});
		await waitFor(() => expect(hook.result.current.restoring).toBe(false));
		await act(async () => {
			await hook.result.current.startSearch();
		});
		await waitFor(() => expect(hook.result.current.stage).toBe("candidates"));
		return hook.result;
	}

	const change = {
		slotKey: "delivery_address",
		addressId: "8",
		addressLabel: "桃園市桃園區",
		keepResults: true,
	};

	it("以現行修訂送 addressId，新修訂之後候選名單與畫面階段保留", async () => {
		const result = await arriveAtCandidates({});
		const submit = vi.fn((_request: unknown) =>
			create(SubmitAnswerResponseSchema, {
				result: {
					requestId: "req-1",
					revisionId: "rev-2",
					reply: "收件地區記下了。",
					question: { slotKey: SlotKey.PACKAGING, prompt: "需要分裝嗎？" },
				},
			}),
		);
		rpc.handlers.submitAnswer = submit as never;
		rpc.handlers.getSnapshot = () =>
			create(GetSnapshotResponseSchema, {
				requestId: "req-1",
				revisionId: "rev-2",
				status: RequestStatus.MATCHING,
			});
		await act(async () => {
			await result.current.submitAnswer(change);
		});
		expect(submit.mock.calls[0][0]).toMatchObject({
			addressId: "8",
			expectedRevisionId: "rev-1",
			slotKey: SlotKey.DELIVERY_ADDRESS,
		});
		expect(result.current.revisionId).toBe("rev-2");
		expect(result.current.stage).toBe("candidates");
		expect(result.current.candidateSet?.candidateSetId).toBe("set-1");
	});

	it("地址不存在時留在草稿、不留買家訊息", async () => {
		const result = await arriveAtCandidates({});
		rpc.handlers.submitAnswer = () => {
			throw new ConnectError("not found", Code.NotFound);
		};
		await act(async () => {
			await result.current.submitAnswer(change);
		});
		expect(result.current.stage).toBe("candidates");
		expect(result.current.candidateSet?.candidateSetId).toBe("set-1");
		expect(result.current.turns).toEqual([]);
		expect(result.current.pendingTurn).toBe(false);
	});
});

describe("以地址簿回答收件地址問題", () => {
	it("SubmitAnswer 帶 address_id、不帶文字與選項，買家訊息顯示縣市與行政區", async () => {
		rpc.handlers.submitTurn = () => submitTurnResponse();
		rpc.handlers.watchRun = vi.fn(() => [
			acceptedEvent("c1"),
			turnResultEvent("c2", {
				reply: "要送到哪裡？",
				question: {
					slotKey: SlotKey.DELIVERY_ADDRESS,
					prompt: "要送到哪裡？",
					allowFreeText: false,
					canSkip: false,
				},
				missingRequired: [SlotKey.DELIVERY_ADDRESS],
			}),
			finishedEvent("c3", RunStatus.SUCCEEDED),
		]);
		const submit = vi.fn((_request: unknown) =>
			create(SubmitAnswerResponseSchema, {}),
		);
		rpc.handlers.submitAnswer = submit;
		const { result } = renderHook(() => useProcurementSession(null, null), {
			wrapper,
		});
		await act(async () => {
			await result.current.submitTurn("芭樂", "client-req-1");
		});
		await waitFor(() => {
			expect(result.current.question?.slotKey).toBe("delivery_address");
		});

		await act(async () => {
			await result.current.submitAnswer({
				slotKey: "delivery_address",
				addressId: "7",
				addressLabel: "臺北市大安區",
			});
		});

		expect(submit).toHaveBeenCalledTimes(1);
		expect(submit.mock.calls[0][0]).toMatchObject({
			slotKey: SlotKey.DELIVERY_ADDRESS,
			addressId: "7",
			freeText: "",
			optionId: "",
			skip: false,
		});
		expect(result.current.turns.map((turn) => turn.text)).toContain(
			"臺北市大安區",
		);
	});
});
