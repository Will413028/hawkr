/** @vitest-environment jsdom */

import { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProcurementCandidate } from "@/features/procurement-assistant/types";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import RfqDraftFlow from "../RfqDraftFlow";
import type { RfqCommandResult, RfqPricePreview } from "../rfq-price-contract";
import type {
	RfqPublicationApproval,
	RfqPublicationExecuteCommand,
	RfqPublicationPreviewCommand,
	RfqPublicationResult,
} from "../rfq-publication-contract";

type PublicationExecute = (
	command: RfqPublicationExecuteCommand,
) => Promise<RfqCommandResult<RfqPublicationResult>>;

type PublicationPreview = (
	command: RfqPublicationPreviewCommand,
) => Promise<RfqCommandResult<RfqPublicationApproval>>;

afterEach(cleanup);

const baseSlots = {
	item: "帆布袋",
	quantity: 100,
	unit: Unit.PIECE,
	deliveryArea: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
	},
	deliveryDate: "2026-08-28",
};

function preview(): RfqPricePreview {
	return {
		buyerRequestedRange: {
			lowerBoundAmount: "58",
			upperBoundAmount: "70",
		},
		quoteTotalRange: null,
	} as RfqPricePreview;
}

function approval(
	overrides: Partial<RfqPublicationApproval> = {},
): RfqPublicationApproval {
	return {
		approvalId: "1234567890123456803",
		approvalVersion: "1",
		audienceHash: "d".repeat(64),
		sellerFacingPayloadHash: "e".repeat(64),
		expiresAt: "2026-08-22T12:36:00Z",
		recipientCount: 1,
		...overrides,
	};
}

function publicationResult(): RfqPublicationResult {
	return {
		publicationId: "1234567890123456804",
		publicationVersion: "1",
		audienceHash: "d".repeat(64),
		sellerFacingPayloadHash: "e".repeat(64),
		publishedAt: "2026-08-22T12:40:00Z",
		replayed: false,
	};
}

function candidate(id: string): ProcurementCandidate {
	return {
		candidateId: id,
		displayName: `候選 ${id}`,
		matchedFacts: [],
		unverifiableFacts: [],
		factsAsOf: "2026-08-14T12:00:00Z",
		selected: true,
	} as unknown as ProcurementCandidate;
}

const EXECUTE_CTA = "確認並送出邀請";
const APPROVE_CTA = "確認並準備發布";

function element(
	candidates: ProcurementCandidate[],
	handlers: {
		onExecuteRfqPublication: PublicationExecute;
		onPreviewRfqPublication: PublicationPreview;
	},
) {
	return React.createElement(
		IntlTestWrapper,
		null,
		React.createElement(RfqDraftFlow, {
			requestId: "1234567890123456788",
			revisionId: "1234567890123456791",
			candidateSetId: "1234567890123456790",
			slots: baseSlots,
			buyerCurrencyCode: "TWD",
			candidates,
			onBackToCandidates: () => {},
			onReturnToConversation: () => {},
			onPreviewRfqPrice: vi.fn(
				async () =>
					({ ok: true, data: preview() }) as RfqCommandResult<RfqPricePreview>,
			),
			onRefreshSnapshot: async () => true,
			onPreviewRfqPublication: handlers.onPreviewRfqPublication,
			onExecuteRfqPublication: handlers.onExecuteRfqPublication,
			approvalEnabled: true,
		}),
	);
}

async function renderApproved(
	candidates: ProcurementCandidate[],
	handlers: {
		onExecuteRfqPublication: PublicationExecute;
		onPreviewRfqPublication: PublicationPreview;
	},
) {
	const { rerender } = render(element(candidates, handlers));

	await driveToApproval();

	return (next: ProcurementCandidate[]) => rerender(element(next, handlers));
}

async function driveToApproval() {
	fireEvent.click(screen.getByRole("button", { name: "查看預計名單" }));
	fireEvent.click(screen.getByRole("button", { name: "取得價格範圍" }));
	fireEvent.change(screen.getByLabelText("希望下限", { exact: false }), {
		target: { value: "58" },
	});
	fireEvent.change(screen.getByLabelText("希望上限", { exact: false }), {
		target: { value: "70" },
	});
	fireEvent.click(screen.getByRole("button", { name: "取得無參考價試算" }));
	await waitFor(() => {
		expect(screen.getByText("希望詢價區間")).toBeTruthy();
	});
	fireEvent.click(
		screen.getByRole("checkbox", { name: /我已核對這份需求版本與價格範圍/ }),
	);
	fireEvent.click(screen.getByRole("button", { name: "檢視不可變 RFQ 快照" }));
	await waitFor(() => {
		expect(screen.getByText("重新確認 RFQ 快照")).toBeTruthy();
	});
	fireEvent.click(
		screen.getByRole("checkbox", {
			name: /我已重新檢查需求、希望價格與發布受眾/,
		}),
	);
	fireEvent.click(screen.getByRole("button", { name: APPROVE_CTA }));
	await waitFor(() => {
		expect(screen.getByRole("button", { name: EXECUTE_CTA })).toBeTruthy();
	});
}

async function renderApprovedWithOwnRoot(
	candidates: ProcurementCandidate[],
	handlers: {
		onExecuteRfqPublication: PublicationExecute;
		onPreviewRfqPublication: PublicationPreview;
	},
) {
	const container = document.createElement("div");
	document.body.appendChild(container);
	const root = createRoot(container);
	await act(async () => {
		root.render(element(candidates, handlers));
	});

	await driveToApproval();

	return {
		commitWithoutEffects(next: ProcurementCandidate[]) {
			flushSync(() => root.render(element(next, handlers)));
		},
		async flushEffects() {
			await act(async () => {});
		},
		async unmount() {
			await act(async () => {
				root.unmount();
			});
			container.remove();
		},
	};
}

function handlers(approvals: RfqPublicationApproval[] = [approval()]) {
	const queue = [...approvals];
	return {
		onExecuteRfqPublication: vi.fn(
			async () =>
				({
					ok: true,
					data: publicationResult(),
				}) as RfqCommandResult<RfqPublicationResult>,
		) as unknown as PublicationExecute,
		onPreviewRfqPublication: vi.fn(
			async (): Promise<RfqCommandResult<RfqPublicationApproval>> => ({
				ok: true,
				data:
					queue.length > 1
						? (queue.shift() as RfqPublicationApproval)
						: queue[0],
			}),
		),
	};
}

describe("RfqDraftFlow — 核准只對它核准過的那份受眾有效", () => {
	it("受眾換成另一組候選後，舊核准不可執行", async () => {
		const h = handlers();
		const rerenderWith = await renderApproved([candidate("seller-a")], h);

		rerenderWith([candidate("seller-b"), candidate("seller-c")]);

		await waitFor(() => {
			expect(screen.queryByRole("button", { name: EXECUTE_CTA })).toBeNull();
		});
		expect(screen.getByRole("button", { name: APPROVE_CTA })).toBeTruthy();
		expect(h.onExecuteRfqPublication).not.toHaveBeenCalled();
	});

	it("只改順序也要作廢：受眾身分包含有序的收件人清單", async () => {
		const h = handlers();
		const a = candidate("seller-a");
		const b = candidate("seller-b");
		const rerenderWith = await renderApproved([a, b], h);

		rerenderWith([b, a]);

		await waitFor(() => {
			expect(screen.queryByRole("button", { name: EXECUTE_CTA })).toBeNull();
		});
	});

	it("完全相同的 rerender 不得作廢核准", async () => {
		const h = handlers();
		const rerenderWith = await renderApproved([candidate("seller-a")], h);

		rerenderWith([candidate("seller-a")]);

		expect(screen.getByRole("button", { name: EXECUTE_CTA })).toBeTruthy();
	});

	it("重新核准後 execute 帶的是新核准，不是舊的那一份", async () => {
		const h = handlers([
			approval({ approvalId: "1111111111111111111" }),
			approval({ approvalId: "2222222222222222222", approvalVersion: "2" }),
		]);
		const rerenderWith = await renderApproved([candidate("seller-a")], h);

		rerenderWith([candidate("seller-b")]);
		await waitFor(() => {
			expect(screen.queryByRole("button", { name: EXECUTE_CTA })).toBeNull();
		});

		fireEvent.click(
			screen.getByRole("checkbox", {
				name: /我已重新檢查需求、希望價格與發布受眾/,
			}),
		);
		fireEvent.click(screen.getByRole("button", { name: APPROVE_CTA }));
		await waitFor(() => {
			expect(screen.getByRole("button", { name: EXECUTE_CTA })).toBeTruthy();
		});
		fireEvent.click(screen.getByRole("button", { name: EXECUTE_CTA }));

		await waitFor(() => {
			expect(h.onExecuteRfqPublication).toHaveBeenCalledTimes(1);
		});
		const command = (
			h.onExecuteRfqPublication as unknown as ReturnType<typeof vi.fn>
		).mock.calls[0][0] as RfqPublicationExecuteCommand;
		expect(command.approval.approvalId).toBe("2222222222222222222");
	});

	it("名單被清空後 execute 不可用（fail closed 不只在 preview 階段）", async () => {
		const h = handlers();
		const rerenderWith = await renderApproved([candidate("seller-a")], h);

		rerenderWith([]);

		await waitFor(() => {
			expect(screen.queryByRole("button", { name: EXECUTE_CTA })).toBeNull();
		});
		expect(h.onExecuteRfqPublication).not.toHaveBeenCalled();
	});
});

describe("RfqDraftFlow — execute 送出前再比對一次受眾身分", () => {
	it("effect 還沒跑的視窗裡按下 execute：不得用上一份名單的核准送出", async () => {
		const h = handlers();
		const view = await renderApprovedWithOwnRoot([candidate("seller-a")], h);

		try {
			view.commitWithoutEffects([candidate("seller-b"), candidate("seller-c")]);

			const executeButton = screen.getByRole("button", { name: EXECUTE_CTA });
			expect(screen.getByText("發布核准已建立，尚未送出邀請。")).toBeTruthy();

			executeButton.dispatchEvent(
				new MouseEvent("click", { bubbles: true, cancelable: true }),
			);

			expect(h.onExecuteRfqPublication).not.toHaveBeenCalled();

			await view.flushEffects();
			await waitFor(() => {
				expect(screen.queryByRole("button", { name: EXECUTE_CTA })).toBeNull();
			});
			expect(screen.getByRole("button", { name: APPROVE_CTA })).toBeTruthy();
			expect(h.onExecuteRfqPublication).not.toHaveBeenCalled();
		} finally {
			await view.unmount();
		}
	});

	it("同一份名單在同視窗內按 execute 仍然送得出去（守門不是把 execute 一律擋掉）", async () => {
		const h = handlers();
		const view = await renderApprovedWithOwnRoot([candidate("seller-a")], h);

		try {
			view.commitWithoutEffects([candidate("seller-a")]);

			screen
				.getByRole("button", { name: EXECUTE_CTA })
				.dispatchEvent(new MouseEvent("click", { bubbles: true }));

			await waitFor(() => {
				expect(h.onExecuteRfqPublication).toHaveBeenCalledTimes(1);
			});
		} finally {
			await view.unmount();
		}
	});

	it("已經在飛的 execute 不因畫面改動被作廢或重送：side effect 只有一次", async () => {
		const executed: RfqPublicationExecuteCommand[] = [];
		let release: (() => void) | undefined;
		const pending = new Promise<void>((resolve) => {
			release = resolve;
		});
		const onExecuteRfqPublication = vi.fn(
			async (
				command: RfqPublicationExecuteCommand,
			): Promise<RfqCommandResult<RfqPublicationResult>> => {
				executed.push(command);
				await pending;
				return { ok: true, data: publicationResult() };
			},
		);
		const h = {
			...handlers(),
			onExecuteRfqPublication:
				onExecuteRfqPublication as unknown as PublicationExecute,
		};
		const rerenderWith = await renderApproved([candidate("seller-a")], h);

		fireEvent.click(screen.getByRole("button", { name: EXECUTE_CTA }));
		await waitFor(() => {
			expect(executed).toHaveLength(1);
		});

		rerenderWith([candidate("seller-b")]);
		await waitFor(() => {
			expect(screen.queryByRole("button", { name: EXECUTE_CTA })).toBeNull();
		});

		await act(async () => {
			release?.();
			await pending;
		});

		await waitFor(() => {
			expect(screen.getByText("已建立發布，邀請已排入處理")).toBeTruthy();
		});
		expect(executed).toHaveLength(1);
		expect(executed[0].approval.approvalId).toBe("1234567890123456803");
	});
});
