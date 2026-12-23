// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfoSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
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
import { toast } from "@/lib/feedback/toast";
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

describe("在詢價草稿變更配送地區", () => {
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
		deliveryArea: {
			regionCode: "TW",
			administrativeArea: "68000",
			locality: "68000010",
		},
		addressLabel: "桃園市桃園區",
		keepResults: true,
	};

	it("以現行修訂送配送地區，新修訂之後候選名單與畫面階段保留", async () => {
		const result = await arriveAtCandidates({});
		const submit = vi.fn((_request: unknown) =>
			create(SubmitAnswerResponseSchema, {
				result: {
					requestId: "req-1",
					revisionId: "rev-2",
					reply: "收件地區記下了。",
					question: {
						slotKey: SlotKey.SPEC,
						prompt: "有指定的品牌、型號、尺寸或顏色嗎？",
					},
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
			deliveryArea: change.deliveryArea,
			expectedRevisionId: "rev-1",
			slotKey: SlotKey.DELIVERY_ADDRESS,
		});
		expect(result.current.revisionId).toBe("rev-2");
		expect(result.current.stage).toBe("candidates");
		expect(result.current.candidateSet?.candidateSetId).toBe("set-1");
	});

	it("伺服器拒絕時留在草稿、不留買家訊息", async () => {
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

	const imageSave = {
		slotKey: "spec",
		referenceImages: [{ key: "a", referenceImageId: "a" }],
		keepResults: true,
		expectedRevisionId: "rev-0",
		clientRequestId: "edit-1",
	};

	it("改參考圖帶呼叫端的版本與冪等鍵，失敗交回呼叫端、不另跳提示", async () => {
		const result = await arriveAtCandidates({});
		vi.mocked(toast.error).mockClear();
		const submit = vi.fn((_request: unknown) => {
			throw new ConnectError("not found", Code.NotFound);
		});
		rpc.handlers.submitAnswer = submit;
		let reply: unknown;
		await act(async () => {
			reply = await result.current.submitAnswer(imageSave);
		});
		expect(submit.mock.calls[0][0]).toMatchObject({
			expectedRevisionId: "rev-0",
			clientRequestId: "edit-1",
		});
		expect(reply).toMatchObject({ detail: expect.any(String) });
		expect(toast.error).not.toHaveBeenCalled();
		expect(result.current.turns).toEqual([]);
	});

	it("回應沒有結果時收回買家訊息，重試不會重複", async () => {
		const result = await arriveAtCandidates({});
		rpc.handlers.submitAnswer = () => ({}) as never;
		let reply: unknown;
		await act(async () => {
			reply = await result.current.submitAnswer(imageSave);
		});
		expect(reply).toMatchObject({ code: "TURN_RESULT_INVALID" });
		expect(result.current.turns).toEqual([]);
	});

	it("需求版本已變：重新讀取並提示，舊清單只送過那一次", async () => {
		const result = await arriveAtCandidates({});
		vi.mocked(toast.error).mockClear();
		const submit = vi.fn((_request: unknown) => {
			throw new ConnectError("stale", Code.Aborted, undefined, [
				{
					desc: ErrorInfoSchema,
					value: create(ErrorInfoSchema, {
						domain: "hawkr",
						reason: "VERSION_CONFLICT",
						metadata: { conflictTarget: "request_revision" },
					}),
				},
			]);
		});
		rpc.handlers.submitAnswer = submit;
		rpc.handlers.getSnapshot = () =>
			create(GetSnapshotResponseSchema, {
				requestId: "req-1",
				revisionId: "rev-2",
				status: RequestStatus.MATCHING,
			});
		await act(async () => {
			await result.current.submitAnswer({
				...imageSave,
				expectedRevisionId: "rev-1",
			});
		});
		expect(result.current.revisionId).toBe("rev-2");
		expect(toast.error).toHaveBeenCalledTimes(1);
		expect(submit).toHaveBeenCalledTimes(1);
	});
});

describe("回答配送地區問題", () => {
	it("SubmitAnswer 帶 delivery_area、不帶文字與選項，買家訊息顯示縣市與行政區", async () => {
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
			await result.current.submitTurn("帆布袋", "client-req-1");
		});
		await waitFor(() => {
			expect(result.current.question?.slotKey).toBe("delivery_address");
		});

		await act(async () => {
			await result.current.submitAnswer({
				slotKey: "delivery_address",
				deliveryArea: {
					regionCode: "TW",
					administrativeArea: "63000",
					locality: "63000030",
				},
				addressLabel: "臺北市大安區",
			});
		});

		expect(submit).toHaveBeenCalledTimes(1);
		expect(submit.mock.calls[0][0]).toMatchObject({
			slotKey: SlotKey.DELIVERY_ADDRESS,
			deliveryArea: {
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000030",
			},
			freeText: "",
			optionId: "",
			skip: false,
		});
		expect(result.current.turns.map((turn) => turn.text)).toContain(
			"臺北市大安區",
		);
	});
});
