/** @vitest-environment jsdom */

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
import type {
	ProcurementCandidateSearch,
	ProcurementSnapshot,
} from "@/features/procurement-assistant/types";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import AssistantWorkspace from "../AssistantWorkspace";
import { hasProcurementResults } from "../session-logic";
import { initialState, restoredStateFrom } from "../useProcurementSession";

const mocked = vi.hoisted(() => ({ session: null as unknown }));

vi.mock("../useProcurementSession", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../useProcurementSession")>();
	return { ...actual, useProcurementSession: () => mocked.session };
});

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

function renderWorkspace() {
	return render(
		React.createElement(AssistantWorkspace, {
			initialRequestId: "1234567890123456788",
		}),
	);
}

const resultsPanel = () =>
	screen.queryByRole("complementary", { name: "採購成果" });
const resultsOpener = () => screen.queryByRole("button", { name: "查看成果" });
const mountedPanel = () => document.getElementById("hawkr-agent-side-panel");

afterEach(cleanup);

function publicationOnlySnapshot(): ProcurementSnapshot {
	return {
		requestId: "1234567890123456788",
		revisionId: "1234567890123456791",
		status: "MATCHING",
		slots: {},
		missingRequired: [],
		runs: [],
		activeRunId: "",
		buyerCurrencyCode: "TWD",
		openConfirmation: null,
		pendingQuestion: null,
		publishedPublication: {
			publicationId: "1234567890123456804",
			version: "1",
			publishedAt: "2026-08-22T12:40:00Z",
			recipientCount: 2,
			queuedCount: 2,
			sellerFacingHash: "a".repeat(64),
		},
	};
}

describe("hasProcurementResults — 成果存在的唯一判準", () => {
	it("只有 publication 也算有成果", () => {
		expect(
			hasProcurementResults({
				stage: "ready",
				candidateSet: null,
				publishedPublication: {
					publicationId: "42",
					version: "1",
					publishedAt: "2026-08-22T12:40:00Z",
					recipientCount: 1,
					queuedCount: 1,
					sellerFacingHash: "a".repeat(64),
				},
			}),
		).toBe(true);
	});

	it("候選輪詢期間的候選集算有成果", () => {
		expect(
			hasProcurementResults({
				stage: "candidates",
				candidateSet: { candidateSetId: "7" },
				publishedPublication: null,
			}),
		).toBe(true);
	});

	it("兩者皆無就是沒有成果", () => {
		expect(
			hasProcurementResults({
				stage: "ready",
				candidateSet: null,
				publishedPublication: null,
			}),
		).toBe(false);
	});

	it("stage 還沒到 candidates 時，光有候選集不算（維持既有行為）", () => {
		expect(
			hasProcurementResults({
				stage: "ready",
				candidateSet: { candidateSetId: "7" },
				publishedPublication: null,
			}),
		).toBe(false);
	});
});

describe("重整後的真實還原狀態", () => {
	it("restoredStateFrom 產出的 publication-only 狀態必須判定為有成果", () => {
		const restored = restoredStateFrom(null, publicationOnlySnapshot());

		expect(restored.candidateSet).toBeNull();
		expect(restored.stage).not.toBe("candidates");
		expect(restored.publishedPublication).not.toBeNull();
		expect(
			hasProcurementResults({
				stage: restored.stage as never,
				candidateSet: restored.candidateSet ?? null,
				publishedPublication: restored.publishedPublication ?? null,
			}),
		).toBe(true);
	});
});

function restoredPublicationOnly() {
	return restoredStateFrom(null, publicationOnlySnapshot());
}

function candidateOnlyState() {
	const candidateSet: ProcurementCandidateSearch = {
		requestId: "1234567890123456788",
		runId: "1234567890123456792",
		candidateSetId: "1234567890123456790",
		status: "SUCCEEDED",
		failureReason: RunFailureReason.UNSPECIFIED,
		candidates: [],
	};
	return {
		requestId: "1234567890123456788",
		revisionId: "1234567890123456791",
		stage: "candidates" as const,
		candidateSet,
	};
}

describe("真 render：重整後的成果面板看得見也打得開", () => {
	it("desktop／publication-only：面板自己就展開，關掉後還能再開", async () => {
		setViewport(true);
		mocked.session = sessionWith(restoredPublicationOnly());
		renderWorkspace();

		await waitFor(() => {
			expect(resultsPanel()).not.toBeNull();
		});

		fireEvent.click(screen.getByRole("button", { name: "回到對話" }));
		await waitFor(() => {
			expect(resultsPanel()).toBeNull();
		});

		const opener = resultsOpener();
		expect(opener).not.toBeNull();
		expect((opener as HTMLButtonElement).disabled).toBe(false);
		fireEvent.click(opener as HTMLButtonElement);
		await waitFor(() => {
			expect(resultsPanel()).not.toBeNull();
		});
	});

	it("mobile／publication-only：不自動展開，但入口打得開、關得掉、再開得起來", async () => {
		setViewport(false);
		mocked.session = sessionWith(restoredPublicationOnly());
		renderWorkspace();

		expect(resultsPanel()).toBeNull();
		expect(resultsOpener()).not.toBeNull();

		fireEvent.click(screen.getByRole("button", { name: "查看成果" }));
		await waitFor(() => {
			expect(resultsPanel()).not.toBeNull();
		});

		fireEvent.click(screen.getByRole("button", { name: "回到對話" }));
		await waitFor(() => {
			expect(resultsPanel()).toBeNull();
		});

		fireEvent.click(screen.getByRole("button", { name: "查看成果" }));
		await waitFor(() => {
			expect(resultsPanel()).not.toBeNull();
		});
	});

	it("正控制：candidate-only 在 desktop 一樣看得見（兩個來源走同一條路）", async () => {
		setViewport(true);
		mocked.session = sessionWith(candidateOnlyState());
		renderWorkspace();

		await waitFor(() => {
			expect(resultsPanel()).not.toBeNull();
		});
	});

	it("負控制：兩者皆無時，入口與面板都不存在", async () => {
		setViewport(true);
		mocked.session = sessionWith({
			requestId: "1234567890123456788",
			revisionId: "1234567890123456791",
			stage: "ready",
		});
		renderWorkspace();

		await waitFor(() => {
			expect(
				screen.getByRole("log", { name: "Hawkr Agent 採購經理紀錄" }),
			).toBeTruthy();
		});
		expect(resultsOpener()).toBeNull();
		expect(mountedPanel()).toBeNull();
	});

	it("負控制：處理中時面板仍掛著但不可見，入口也按不動（鎖定由 isProcessing 控制）", async () => {
		setViewport(true);
		mocked.session = sessionWith({
			...restoredPublicationOnly(),
			pendingTurn: true,
		});
		renderWorkspace();

		await waitFor(() => {
			expect(mountedPanel()).not.toBeNull();
		});
		expect(resultsPanel()).toBeNull();
		expect((resultsOpener() as HTMLButtonElement).disabled).toBe(true);
	});
});

describe("品項卡選「其他」後填描述", () => {
	it("只把 free_text 交給 submitAnswer，不同時帶 option_id", async () => {
		setViewport(true);
		const session = sessionWith({
			requestId: "1234567890123456788",
			revisionId: "1234567890123456791",
			stage: "clarifying",
			question: {
				slotKey: "crop_disambiguation",
				prompt: "請選擇品項",
				options: [{ optionId: "item-other", label: "自行描述品項" }],
				allowFreeText: false,
				canSkip: false,
			},
		});
		mocked.session = session;
		renderWorkspace();

		const description = await screen.findByRole("textbox", {
			name: "品項描述",
		});
		fireEvent.change(description, { target: { value: "米白色帆布袋" } });
		fireEvent.click(screen.getByRole("button", { name: "確認品項" }));

		expect(session.submitAnswer).toHaveBeenCalledTimes(1);
		expect(vi.mocked(session.submitAnswer).mock.calls[0][0]).toStrictEqual({
			slotKey: "crop_disambiguation",
			freeText: "米白色帆布袋",
		});
	});
});
