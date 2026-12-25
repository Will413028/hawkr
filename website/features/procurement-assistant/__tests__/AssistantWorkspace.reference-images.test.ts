/** @vitest-environment jsdom */

import { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import { RunFailureReason } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	act,
	cleanup,
	fireEvent,
	render as renderWithoutIntl,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProcurementSnapshot } from "@/features/procurement-assistant/types";
import { uploadImageFile } from "@/lib/media/upload";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import AssistantWorkspace from "../AssistantWorkspace";
import { AGENT_CAPABILITIES_OFF } from "../capabilities";
import { initialState, restoredStateFrom } from "../useProcurementSession";

const mocked = vi.hoisted(() => ({ session: null as unknown }));

vi.mock("../useProcurementSession", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../useProcurementSession")>();
	return { ...actual, useProcurementSession: () => mocked.session };
});

vi.mock("@/lib/media/upload", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/lib/media/upload")>()),
	uploadImageFile: vi.fn(),
}));

vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	usePathname: () => "/account/messages/assistant/procurement",
}));

vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({
		status: "signedIn",
		activeRole: "buyer",
		identity: { accountId: "1001", nickname: "測試買家" },
	}),
}));

class NoopResizeObserver {
	observe() {}
	unobserve() {}
	disconnect() {}
}
vi.stubGlobal("ResizeObserver", NoopResizeObserver);

type Session = ReturnType<
	typeof import("../useProcurementSession").useProcurementSession
>;

function sessionWith(state: Partial<ReturnType<typeof initialState>>): Session {
	return {
		...initialState(),
		...state,
		restoring: false,
		pendingSelectionCandidateIds: new Set<string>(),
		reset: vi.fn(),
		submitTurn: vi.fn(),
		submitAnswer: vi.fn(),
		rewindSlot: vi.fn(),
		startSearch: vi.fn(),
		retryPolling: vi.fn(),
		toggleSelection: vi.fn(),
		previewRfqPrice: vi.fn(),
		confirmRfqSnapshot: vi.fn(),
		previewRfqPublication: vi.fn(),
		executeRfqPublication: vi.fn(),
		refreshCurrentSnapshot: vi.fn(),
		resume: vi.fn(),
	} as unknown as Session;
}

function setViewport(desktop: boolean) {
	window.matchMedia = ((query: string) => ({
		matches: desktop,
		media: query,
		onchange: null,
		addListener: () => {},
		removeListener: () => {},
		addEventListener: () => {},
		removeEventListener: () => {},
		dispatchEvent: () => false,
	})) as unknown as typeof window.matchMedia;
}

const render = (
	ui: React.ReactElement,
	options?: Parameters<typeof renderWithoutIntl>[1],
) => renderWithoutIntl(ui, { ...options, wrapper: IntlTestWrapper });

function _renderWorkspace() {
	return render(
		React.createElement(AssistantWorkspace, {
			initialRequestId: "1234567890123456788",
		}),
	);
}

const upload = vi.mocked(uploadImageFile);

afterEach(() => {
	cleanup();
	upload.mockReset();
});

const asset = {
	stagedToken: "tok",
	previewUrl: "https://media.example.com/preview",
};

function deferred<T>() {
	let resolve!: (value: T) => void;
	const promise = new Promise<T>((done) => {
		resolve = done;
	});
	return { promise, resolve };
}

function draftState(state: Partial<ReturnType<typeof initialState>> = {}) {
	return {
		requestId: "1234567890123456788",
		revisionId: "1234567890123456791",
		stage: "candidates" as const,
		buyerCurrencyCode: "TWD",
		slots: {
			item: "帆布袋",
			quantity: 100,
			unit: Unit.PIECE,
			deliveryArea: {
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000030",
			},
		},
		candidateSet: {
			requestId: "1234567890123456788",
			runId: "1234567890123456792",
			candidateSetId: "1234567890123456790",
			status: "SUCCEEDED" as const,
			failureReason: RunFailureReason.UNSPECIFIED,
			candidates: [
				{
					candidateId: "seller-green",
					displayName: "範例好物合作社",
					matchedFacts: [],
					unverifiableFacts: [],
					factsAsOf: "2026-08-14T12:00:00Z",
					selected: true,
				},
			],
		},
		...state,
	};
}

const workspace = () =>
	React.createElement(AssistantWorkspace, {
		initialRequestId: "1234567890123456788",
		capabilities: {
			...AGENT_CAPABILITIES_OFF,
			WEB_PROCUREMENT_RFQ_PRICE_RANGE_V1: true,
			WEB_PROCUREMENT_RFQ_APPROVAL_V1: true,
		},
	});

const kept = (id: string) => ({
	key: id,
	referenceImageId: id,
	url: `https://media.example.com/${id}`,
});

type Submit = Session["submitAnswer"];
type State = Partial<ReturnType<typeof initialState>>;

const failure = { code: "UNAVAILABLE", detail: "伺服器現在無法處理" };

async function openDraft(
	submitAnswer: Submit,
	images: unknown[] = [kept("a"), kept("b")],
	extra: State = {},
) {
	setViewport(true);
	const session = (state: State) => {
		const base = draftState({ ...extra, ...state });
		return {
			...sessionWith({
				...base,
				slots: { ...base.slots, referenceImages: images } as never,
			}),
			submitAnswer,
		};
	};
	mocked.session = session({});
	const view = render(workspace());
	fireEvent.click(await screen.findByRole("button", { name: "建立詢價草稿" }));
	const draft = await waitFor(() => {
		const found = document.querySelector(".assistant-rfq-draft");
		expect(found === null).toBe(false);
		return found as HTMLElement;
	});
	const update = (state: State) => {
		mocked.session = session(state);
		view.rerender(workspace());
	};
	return { draft, update };
}

const changeButton = () =>
	screen.getByRole("button", { name: "更改參考圖" }) as HTMLButtonElement;

async function openEditor(submitAnswer: Submit, images?: unknown[]) {
	const opened = await openDraft(submitAnswer, images);
	fireEvent.click(changeButton());
	const dialog = await screen.findByRole("dialog", { name: "更改參考圖" });
	const button = (name: string) =>
		within(dialog).getByRole("button", { name }) as HTMLButtonElement;
	const removeFirst = () =>
		fireEvent.click(within(dialog).getAllByRole("button", { name: "移除" })[0]);
	return { ...opened, dialog, button, removeFirst };
}

const editor = () => screen.queryByRole("dialog", { name: "更改參考圖" });

const sent = (submitAnswer: ReturnType<typeof vi.fn>) =>
	submitAnswer.mock.calls.map((call) => call[0] as Parameters<Submit>[0]);

describe("詢價草稿的參考圖", () => {
	it("核對頁只顯示圖，沒有新增或移除的控制項", async () => {
		const { draft } = await openDraft(vi.fn(), [
			kept("a"),
			{ key: "gone", referenceImageId: "gone" },
		]);
		expect(draft.querySelector('input[type="file"]') === null).toBe(true);
		expect(
			within(draft).queryByRole("button", { name: "移除", hidden: true }) ===
				null,
		).toBe(true);
		expect(within(draft).getByAltText("參考圖 1")).toBeTruthy();
		expect(within(draft).getByText("買家已移除")).toBeTruthy();
	});

	it("沒有圖時寫沒有參考圖", async () => {
		const { draft } = await openDraft(vi.fn(), []);
		expect(within(draft).getByText("沒有參考圖")).toBeTruthy();
	});

	it("儲存只送一次，帶開啟時的版本，成功才關", async () => {
		const reply = deferred<true>();
		const submitAnswer = vi.fn((_answer: unknown) => reply.promise);
		const { button, removeFirst } = await openEditor(submitAnswer);
		expect(button("儲存").disabled).toBe(true);
		removeFirst();
		expect(submitAnswer).not.toHaveBeenCalled();
		fireEvent.click(button("儲存"));
		fireEvent.click(button("儲存"));
		expect(sent(submitAnswer)).toEqual([
			{
				slotKey: "spec",
				referenceImages: [kept("b")],
				keepResults: true,
				expectedRevisionId: "1234567890123456791",
				clientRequestId: expect.any(String),
			},
		]);
		expect(button("取消").disabled).toBe(true);
		expect(editor() === null).toBe(false);
		reply.resolve(true);
		await waitFor(() => expect(editor() === null).toBe(true));
	});

	it("已清除的圖不進編輯清單，仍能加新圖並儲存", async () => {
		upload.mockResolvedValue(asset);
		const submitAnswer = vi.fn(async (_answer: unknown) => true as const);
		const gone = ["x", "y", "z"].map((id) => ({
			key: id,
			referenceImageId: id,
		}));
		const { dialog, button } = await openEditor(submitAnswer, gone);
		expect(button("儲存").disabled).toBe(true);
		fireEvent.change(
			dialog.querySelector('input[type="file"]') as HTMLInputElement,
			{ target: { files: [new File(["x"], "a.png", { type: "image/png" })] } },
		);
		await waitFor(() => expect(button("儲存").disabled).toBe(false));
		fireEvent.click(button("儲存"));
		await waitFor(() => expect(submitAnswer).toHaveBeenCalledTimes(1));
		expect(
			sent(submitAnswer)[0].referenceImages?.map((image) => [
				image.referenceImageId,
				image.stagedToken,
			]),
		).toEqual([[undefined, asset.stagedToken]]);
	});

	it("失敗留在視窗；同一份清單沿用冪等鍵，改了清單才換", async () => {
		const submitAnswer = vi.fn(async (_answer: unknown) => failure as never);
		const { dialog, button, removeFirst } = await openEditor(submitAnswer);
		removeFirst();
		fireEvent.click(button("儲存"));
		expect((await within(dialog).findByRole("alert")).textContent).toBe(
			failure.detail,
		);
		expect(
			within(dialog).getAllByRole("button", { name: "移除" }),
		).toHaveLength(1);
		await waitFor(() => expect(button("儲存").disabled).toBe(false));
		fireEvent.click(button("儲存"));
		await waitFor(() => expect(button("儲存").disabled).toBe(false));
		removeFirst();
		fireEvent.click(button("儲存"));
		await waitFor(() => expect(submitAnswer).toHaveBeenCalledTimes(3));
		const ids = sent(submitAnswer).map((answer) => answer.clientRequestId);
		expect(ids[1]).toBe(ids[0]);
		expect(ids[2]).not.toBe(ids[0]);
	});

	it("存檔結果不明時鎖住清單，只能用同一個冪等鍵再存一次", async () => {
		const replies: unknown[] = [
			{ code: "NETWORK_ERROR", detail: "連線中斷" },
			failure,
		];
		const submitAnswer = vi.fn(
			async (_answer: unknown) => replies.shift() as never,
		);
		const { dialog, button, removeFirst } = await openEditor(submitAnswer);
		removeFirst();
		fireEvent.click(button("儲存"));
		await within(dialog).findByText(/請再按一次「儲存」/);
		const removeDisabled = () =>
			(
				within(dialog).getByRole("button", {
					name: "移除",
				}) as HTMLButtonElement
			).disabled;
		expect(removeDisabled()).toBe(true);
		fireEvent.click(button("儲存"));
		await within(dialog).findByText(failure.detail);
		const ids = sent(submitAnswer).map((answer) => answer.clientRequestId);
		expect(ids[1]).toBe(ids[0]);
		expect(removeDisabled()).toBe(false);
	});

	it("上傳中不能儲存，但可以取消", async () => {
		const pending = deferred<typeof asset>();
		upload.mockReturnValue(pending.promise);
		const submitAnswer = vi.fn();
		const { dialog, button, removeFirst } = await openEditor(submitAnswer);
		removeFirst();
		fireEvent.change(
			dialog.querySelector('input[type="file"]') as HTMLInputElement,
			{ target: { files: [new File(["x"], "a.png", { type: "image/png" })] } },
		);
		await waitFor(() => expect(upload).toHaveBeenCalled());
		expect(button("儲存").disabled).toBe(true);
		expect(button("取消").disabled).toBe(false);
		fireEvent.click(button("取消"));
		await waitFor(() => expect(editor() === null).toBe(true));
		pending.resolve(asset);
		expect(submitAnswer).not.toHaveBeenCalled();
	});

	it("送出中關不掉", async () => {
		const reply = deferred<true>();
		const { dialog, button, removeFirst } = await openEditor(
			vi.fn((_answer: unknown) => reply.promise),
		);
		removeFirst();
		fireEvent.click(button("儲存"));
		await waitFor(() => expect(button("取消").disabled).toBe(true));
		const backdrop = dialog
			.closest("[data-hk-overlay-root]")
			?.querySelector(":scope > button") as HTMLButtonElement;
		expect(backdrop.disabled).toBe(true);
		fireEvent.keyDown(document, { key: "Escape" });
		expect(editor() === null).toBe(false);
		reply.resolve(true);
		await waitFor(() => expect(editor() === null).toBe(true));
	});

	it("取消不送出，重開是已存的清單", async () => {
		const submitAnswer = vi.fn();
		const { button, removeFirst } = await openEditor(submitAnswer);
		removeFirst();
		fireEvent.click(button("取消"));
		await waitFor(() => expect(editor() === null).toBe(true));
		expect(submitAnswer).not.toHaveBeenCalled();
		fireEvent.click(changeButton());
		const again = await screen.findByRole("dialog", { name: "更改參考圖" });
		expect(within(again).getAllByRole("button", { name: "移除" })).toHaveLength(
			2,
		);
	});

	it("需求版本變了就關掉視窗，舊清單不送出", async () => {
		const submitAnswer = vi.fn();
		const { update, removeFirst } = await openEditor(submitAnswer);
		removeFirst();
		update({ revisionId: "1234567890123456799" });
		await waitFor(() => expect(editor() === null).toBe(true));
		expect(submitAnswer).not.toHaveBeenCalled();
	});

	it.each([
		[
			"已發布",
			{
				publishedPublication: {
					publicationId: "1234567890123456804",
					version: "1",
					publishedAt: "2026-08-22T12:40:00Z",
					recipientCount: 1,
					queuedCount: 1,
					sellerFacingHash: "a".repeat(64),
				},
			},
		],
		["需求處理中", { pendingTurn: true }],
	])("%s 時不能更改", async (_case, state) => {
		const { update } = await openDraft(vi.fn());
		update(state as State);
		const found = document.querySelector<HTMLButtonElement>(
			".assistant-rfq-draft__reference-images button",
		);
		expect(found?.textContent).toBe("更改參考圖");
		expect(found?.disabled).toBe(true);
	});

	it("送出期間結果面板不消失", async () => {
		const reply = deferred<true>();
		const submitAnswer = vi.fn((_answer: unknown) => reply.promise);
		const { update, button, removeFirst } = await openEditor(submitAnswer);
		removeFirst();
		fireEvent.click(button("儲存"));
		update({ pendingTurn: true });
		expect(document.getElementById("hawkr-agent-side-panel")?.hidden).toBe(
			false,
		);
		reply.resolve(true);
	});

	it("前一次修改先結束，後一次還在送時結果面板不消失", async () => {
		const replies = [deferred<true>(), deferred<true>()];
		let next = 0;
		const submitAnswer = vi.fn((_answer: unknown) => replies[next++].promise);
		const { update, button, removeFirst } = await openEditor(submitAnswer);
		removeFirst();
		fireEvent.click(button("儲存"));
		update({ revisionId: "1234567890123456799" });
		await waitFor(() => expect(editor() === null).toBe(true));
		fireEvent.click(changeButton());
		const again = await screen.findByRole("dialog", { name: "更改參考圖" });
		fireEvent.click(within(again).getAllByRole("button", { name: "移除" })[0]);
		fireEvent.click(within(again).getByRole("button", { name: "儲存" }));
		expect(submitAnswer).toHaveBeenCalledTimes(2);
		update({ revisionId: "1234567890123456799", pendingTurn: true });
		await act(async () => replies[0].resolve(true));
		expect(document.getElementById("hawkr-agent-side-panel")?.hidden).toBe(
			false,
		);
		await act(async () => replies[1].resolve(true));
	});
});

describe("重新開啟需求的摘要", () => {
	const summary = (referenceImages: unknown[]) =>
		restoredStateFrom(null, {
			requestId: "1234567890123456788",
			revisionId: "1234567890123456791",
			status: "CLARIFYING",
			slots: {
				referenceImages,
				itemResolution: { displayValue: "帆布包" },
			},
			missingRequired: [],
			runs: [],
			activeRunId: "",
			buyerCurrencyCode: "TWD",
			openConfirmation: null,
			pendingQuestion: null,
			publishedPublication: null,
		} as unknown as ProcurementSnapshot).restoredSummary;

	it("參考圖寫張數，品項分類寫名稱", () => {
		const text = summary([{ key: "a" }, { key: "b" }]);
		expect(text).toContain("參考圖 2 張");
		expect(text).toContain("帆布包");
		expect(text).not.toContain("[object Object]");
	});

	it("沒有參考圖就不列", () => {
		expect(summary([])).not.toContain("參考圖");
	});
});
