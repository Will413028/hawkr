/** @vitest-environment jsdom */

import { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import { RunFailureReason } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	cleanup,
	fireEvent,
	render as renderWithoutIntl,
	screen,
	waitFor,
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

async function startUpload(submitAnswer: Session["submitAnswer"]) {
	setViewport(true);
	const pending = deferred<typeof asset>();
	upload.mockReturnValue(pending.promise);
	const session = (state: Partial<ReturnType<typeof initialState>> = {}) => ({
		...sessionWith(draftState(state)),
		submitAnswer,
	});
	mocked.session = session();
	const view = render(workspace());
	fireEvent.click(await screen.findByRole("button", { name: "建立詢價草稿" }));
	const input = await waitFor(() => {
		const found = view.container.ownerDocument.querySelector(
			'.assistant-rfq-draft input[type="file"]',
		);
		expect(found).not.toBeNull();
		return found as HTMLInputElement;
	});
	fireEvent.change(input, {
		target: { files: [new File(["x"], "a.png", { type: "image/png" })] },
	});
	const update = (state: Partial<ReturnType<typeof initialState>>) => {
		mocked.session = session(state);
		view.rerender(workspace());
	};
	return { finish: () => pending.resolve(asset), update };
}

const nextStep = () =>
	screen.getByRole("button", { name: "查看預計名單" }) as HTMLButtonElement;

const attached = [{ key: "tok", stagedToken: "tok", url: asset.previewUrl }];

const command = {
	slotKey: "spec",
	referenceImages: attached,
	keepResults: true,
};

describe("詢價草稿的參考圖", () => {
	it("上傳中不能換步驟，完成後送出", async () => {
		const submitAnswer = vi.fn(async () => true as const);
		const { finish } = await startUpload(submitAnswer);
		expect(nextStep().disabled).toBe(true);
		finish();
		await waitFor(() => expect(submitAnswer).toHaveBeenCalledWith(command));
		await waitFor(() => expect(nextStep().disabled).toBe(false));
	});

	it("上傳完成時需求處理中：圖留著、可重試，不送出", async () => {
		const submitAnswer = vi.fn(async () => true as const);
		const { finish, update } = await startUpload(submitAnswer);
		update({ pendingTurn: true });
		finish();
		const resend = await screen.findByRole("button", {
			name: "重新送出",
			hidden: true,
		});
		expect(submitAnswer).not.toHaveBeenCalled();
		expect((resend as HTMLButtonElement).disabled).toBe(true);
		update({});
		expect(nextStep().disabled).toBe(true);
		fireEvent.click(screen.getByRole("button", { name: "重新送出" }));
		await waitFor(() => expect(submitAnswer).toHaveBeenCalledWith(command));
		await waitFor(() =>
			expect(screen.queryByRole("button", { name: "重新送出" })).toBeNull(),
		);
	});

	it("送出期間結果面板不消失", async () => {
		const sent = deferred<true>();
		const submitAnswer = vi.fn(() => sent.promise);
		const { finish, update } = await startUpload(submitAnswer);
		finish();
		await waitFor(() => expect(submitAnswer).toHaveBeenCalled());
		update({ pendingTurn: true });
		expect(
			screen.queryByRole("complementary", { name: "採購成果" }),
		).not.toBeNull();
		sent.resolve(true);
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
