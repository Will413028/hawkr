/** @vitest-environment jsdom */

import { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import {
	cleanup,
	fireEvent,
	render as renderWithoutIntl,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import zhTW from "@/messages/zh-TW.json";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import RfqDraftFlow from "../RfqDraftFlow";
import type { RfqCommandResult, RfqPricePreview } from "../rfq-price-contract";
import type {
	RfqPublicationApproval,
	RfqPublicationPreviewCommand,
} from "../rfq-publication-contract";

const render = (ui: React.ReactElement) =>
	renderWithoutIntl(ui, { wrapper: IntlTestWrapper });

type PublicationPreview = (
	command: RfqPublicationPreviewCommand,
) => Promise<RfqCommandResult<RfqPublicationApproval>>;

const NOW_MS = Date.parse("2026-09-13T16:30:00Z");
const TODAY_TAIPEI = "2026-09-14";
const YESTERDAY_TAIPEI = "2026-09-13";

beforeEach(() => {
	vi.spyOn(Date, "now").mockReturnValue(NOW_MS);
});

afterEach(() => {
	vi.restoreAllMocks();
	cleanup();
});

const baseSlots = {
	item: "帆布袋",
	quantity: 100,
	unit: Unit.PIECE,
	deliveryArea: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
	},
	deliveryDate: "2026-09-28",
};

function preview(): RfqPricePreview {
	return {
		buyerCurrencyCode: "TWD",
		buyerRequestedRange: {
			lowerBoundAmount: "58",
			upperBoundAmount: "70",
		},
		quoteTotalRange: null,
	};
}

function approval(): RfqPublicationApproval {
	return {
		approvalId: "1234567890123456803",
		approvalVersion: "1",
		audienceHash: "d".repeat(64),
		sellerFacingPayloadHash: "e".repeat(64),
		expiresAt: "2026-09-16T12:36:00Z",
		recipientCount: 1,
	};
}

function publicationSpy() {
	const commands: RfqPublicationPreviewCommand[] = [];
	const fn = vi.fn(async (command: RfqPublicationPreviewCommand) => {
		commands.push(command);
		return {
			ok: true,
			data: approval(),
		} as RfqCommandResult<RfqPublicationApproval>;
	});
	return { fn, commands };
}

async function renderAtReconfirm(
	onPreviewRfqPublication: PublicationPreview = vi.fn(
		async () =>
			({
				ok: true,
				data: approval(),
			}) as RfqCommandResult<RfqPublicationApproval>,
	),
) {
	const data = preview();
	render(
		React.createElement(RfqDraftFlow, {
			requestId: "1234567890123456788",
			revisionId: "1234567890123456791",
			candidateSetId: "1234567890123456790",
			slots: baseSlots,
			buyerCurrencyCode: "TWD",
			candidates: [
				{
					candidateId: "seller-green",
					displayName: "範例好物合作社",
					matchedFacts: [],
					unverifiableFacts: [],
					factsAsOf: "2026-09-10T12:00:00Z",
					selected: false,
				},
			],
			onBackToCandidates: () => {},
			onReturnToConversation: () => {},
			onPreviewRfqPrice: vi.fn(
				async () => ({ ok: true, data }) as RfqCommandResult<RfqPricePreview>,
			),
			onRefreshSnapshot: async () => true,
			onPreviewRfqPublication,
			onExecuteRfqPublication: vi.fn(async () => {
				throw new Error("這個測試不應該送出發布");
			}),
			approvalEnabled: true,
		}),
	);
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
}

const deadlineInput = () =>
	screen.getByLabelText(/回覆期限/) as HTMLInputElement;

const reconfirmCheckbox = () =>
	screen.getByRole("checkbox", {
		name: /我已重新檢查需求、希望價格與發布受眾/,
	});

describe("RfqDraftFlow — 回覆期限", () => {
	it("R-01 上有一個回覆期限輸入，格式是曆日", async () => {
		await renderAtReconfirm();

		const input = deadlineInput();
		expect(input.type).toBe("date");
		expect(input.value).toBe("");
	});

	it("送出台北曆日 YYYY-MM-DD，不是 RFC3339", async () => {
		const { fn: onPreviewRfqPublication, commands } = publicationSpy();
		await renderAtReconfirm(onPreviewRfqPublication);

		fireEvent.change(deadlineInput(), { target: { value: "2026-09-20" } });
		fireEvent.click(reconfirmCheckbox());
		fireEvent.click(screen.getByRole("button", { name: "確認並準備發布" }));

		await waitFor(() => {
			expect(onPreviewRfqPublication).toHaveBeenCalledTimes(1);
		});
		const [command] = commands;
		expect(command.responseDeadline).toBe("2026-09-20");
	});

	it("沒填也能取得發布核准", async () => {
		const { fn: onPreviewRfqPublication, commands } = publicationSpy();
		await renderAtReconfirm(onPreviewRfqPublication);

		fireEvent.click(reconfirmCheckbox());
		expect(
			screen
				.getByRole("button", { name: "確認並準備發布" })
				.hasAttribute("disabled"),
		).toBe(false);
		fireEvent.click(screen.getByRole("button", { name: "確認並準備發布" }));

		await waitFor(() => {
			expect(onPreviewRfqPublication).toHaveBeenCalledTimes(1);
		});
	});

	it("沒填時 command 的 responseDeadline 是 undefined", async () => {
		const { fn: onPreviewRfqPublication, commands } = publicationSpy();
		await renderAtReconfirm(onPreviewRfqPublication);

		fireEvent.click(reconfirmCheckbox());
		fireEvent.click(screen.getByRole("button", { name: "確認並準備發布" }));

		await waitFor(() => {
			expect(onPreviewRfqPublication).toHaveBeenCalledTimes(1);
		});
		const [command] = commands;
		expect(command.responseDeadline).toBeUndefined();
	});

	it("下限是台北的今天，不是 UTC 的今天", async () => {
		await renderAtReconfirm();

		expect(deadlineInput().getAttribute("min")).toBe(TODAY_TAIPEI);
	});

	it("早於今天時擋下發布並說明原因", async () => {
		const { fn: onPreviewRfqPublication, commands } = publicationSpy();
		await renderAtReconfirm(onPreviewRfqPublication);

		fireEvent.change(deadlineInput(), {
			target: { value: YESTERDAY_TAIPEI },
		});
		fireEvent.click(reconfirmCheckbox());

		expect(
			screen.getByText(zhTW.errors.procurement.responseDeadlinePast),
		).toBeTruthy();
		const cta = screen.getByRole("button", { name: "確認並準備發布" });
		expect(cta.hasAttribute("disabled")).toBe(true);
		fireEvent.click(cta);
		expect(onPreviewRfqPublication).not.toHaveBeenCalled();
	});

	it("選今天不算過期", async () => {
		await renderAtReconfirm();

		fireEvent.change(deadlineInput(), { target: { value: TODAY_TAIPEI } });
		fireEvent.click(reconfirmCheckbox());

		expect(
			screen.queryByText(zhTW.errors.procurement.responseDeadlinePast),
		).toBeNull();
		expect(
			screen
				.getByRole("button", { name: "確認並準備發布" })
				.hasAttribute("disabled"),
		).toBe(false);
	});

	it("上限是台北今天起 90 天", async () => {
		await renderAtReconfirm();

		expect(deadlineInput().getAttribute("max")).toBe("2026-12-13");
	});

	it("晚於 90 天時擋下發布並說明原因", async () => {
		const { fn: onPreviewRfqPublication } = publicationSpy();
		await renderAtReconfirm(onPreviewRfqPublication);

		fireEvent.change(deadlineInput(), { target: { value: "2026-12-14" } });
		fireEvent.click(reconfirmCheckbox());

		expect(screen.getByText("回覆期限不能晚於 90 天後")).toBeTruthy();
		const cta = screen.getByRole("button", { name: "確認並準備發布" });
		expect(cta.hasAttribute("disabled")).toBe(true);
		fireEvent.click(cta);
		expect(onPreviewRfqPublication).not.toHaveBeenCalled();
	});

	it("剛好第 90 天可以", async () => {
		await renderAtReconfirm();

		fireEvent.change(deadlineInput(), { target: { value: "2026-12-13" } });
		fireEvent.click(reconfirmCheckbox());

		expect(screen.queryByText("回覆期限不能晚於 90 天後")).toBeNull();
		expect(
			screen
				.getByRole("button", { name: "確認並準備發布" })
				.hasAttribute("disabled"),
		).toBe(false);
	});

	it("改期限會作廢既有核准", async () => {
		const { fn: onPreviewRfqPublication, commands } = publicationSpy();
		await renderAtReconfirm(onPreviewRfqPublication);

		fireEvent.click(reconfirmCheckbox());
		fireEvent.click(screen.getByRole("button", { name: "確認並準備發布" }));
		await waitFor(() => {
			expect(screen.getByText("1 位候選")).toBeTruthy();
		});

		fireEvent.change(deadlineInput(), { target: { value: "2026-09-21" } });

		expect(screen.queryByText("1 位候選")).toBeNull();
		expect(
			screen
				.getByRole("button", { name: "確認並準備發布" })
				.hasAttribute("disabled"),
		).toBe(false);

		fireEvent.click(screen.getByRole("button", { name: "確認並準備發布" }));
		await waitFor(() => {
			expect(onPreviewRfqPublication).toHaveBeenCalledTimes(2);
		});
		expect(commands[1].responseDeadline).toBe("2026-09-21");
	});
});
