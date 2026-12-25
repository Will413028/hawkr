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
import { afterEach, describe, expect, it, vi } from "vitest";
import zhTW from "@/messages/zh-TW.json";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import RfqDraftFlow from "../RfqDraftFlow";
import type {
	RfqCommandResult,
	RfqPricePreview,
	RfqPricePreviewCommand,
} from "../rfq-price-contract";

const render = (ui: React.ReactElement) =>
	renderWithoutIntl(ui, { wrapper: IntlTestWrapper });

afterEach(cleanup);

const REQUEST_ID = "1234567890123456788";
const REVISION_ID = "1234567890123456791";

const baseSlots = {
	item: "帆布托特包",
	quantity: 50,
	unit: Unit.PIECE,
	deliveryArea: {
		regionCode: "TW",
		administrativeArea: "68000",
		locality: "68000010",
	},
	deliveryDate: "2026-09-01",
};

const candidates = [
	{
		candidateId: "seller-green",
		displayName: "範例好物合作社",
		matchedFacts: [],
		unverifiableFacts: [],
		factsAsOf: "2026-08-14T12:00:00Z",
		selected: false,
	},
];

function preview(
	overrides: Partial<RfqPricePreview["buyerRequestedRange"]> = {},
): RfqPricePreview {
	return {
		buyerCurrencyCode: "TWD",
		buyerRequestedRange: {
			lowerBoundAmount: "58",
			upperBoundAmount: "70",
			...overrides,
		},
		quoteTotalRange: null,
	};
}

function echoPreview(command: RfqPricePreviewCommand): RfqPricePreview {
	return preview({
		lowerBoundAmount: command.buyerRequestedRange.lowerBoundAmount,
		upperBoundAmount: command.buyerRequestedRange.upperBoundAmount,
	});
}

async function renderAtStep2(
	onPreviewRfqPrice: (
		command: RfqPricePreviewCommand,
	) => Promise<RfqCommandResult<RfqPricePreview>>,
	buyerCurrencyCode = "TWD",
) {
	render(
		React.createElement(RfqDraftFlow, {
			requestId: REQUEST_ID,
			revisionId: REVISION_ID,
			candidateSetId: "candidate-set-unit",
			slots: baseSlots,
			buyerCurrencyCode,
			candidates,
			onBackToCandidates: () => {},
			onReturnToConversation: () => {},
			onPreviewRfqPrice,
			onPreviewRfqPublication: vi.fn(),
			onExecuteRfqPublication: vi.fn(async () => {
				throw new Error("這個測試不應該送出發布");
			}),
			onRefreshSnapshot: async () => true,
			approvalEnabled: true,
		}),
	);
	fireEvent.click(screen.getByRole("button", { name: "查看預計名單" }));
	fireEvent.click(screen.getByRole("button", { name: "取得價格範圍" }));
}

function fillRange(lower: string, upper: string) {
	fireEvent.change(screen.getByLabelText("希望下限", { exact: false }), {
		target: { value: lower },
	});
	fireEvent.change(screen.getByLabelText("希望上限", { exact: false }), {
		target: { value: upper },
	});
}

describe("RfqDraftFlow — 希望詢價區間", () => {
	it("伺服器給 TWD 時區間標籤是 NT$ 與新台幣整數", async () => {
		await renderAtStep2(vi.fn());
		expect(document.body.textContent).toContain("NT$");
		expect(document.body.textContent).toContain("新台幣整數");
	});

	it("伺服器給非 TWD 幣別時標籤與錯誤訊息不出現 NT$ 或新台幣", async () => {
		await renderAtStep2(vi.fn(), "USD");
		expect(document.body.textContent).not.toContain("NT$");
		expect(document.body.textContent).not.toContain("新台幣");
		fillRange("0", "5");
		await waitFor(() =>
			expect(document.body.textContent).toContain("希望下限須為大於 0 的"),
		);
		expect(document.body.textContent).not.toContain("新台幣");
		expect(document.body.textContent).not.toContain("NT$");
	});

	it("進入價格步驟時不自動試算，欄位空白", async () => {
		const onPreviewRfqPrice = vi.fn(async (command: RfqPricePreviewCommand) => {
			return {
				ok: true,
				data: echoPreview(command),
			} as RfqCommandResult<RfqPricePreview>;
		});

		await renderAtStep2(onPreviewRfqPrice);

		await waitFor(() =>
			expect(screen.getByLabelText("希望下限", { exact: false })).toBeTruthy(),
		);
		expect(
			(screen.getByLabelText("希望下限", { exact: false }) as HTMLInputElement)
				.value,
		).toBe("");
		expect(
			(screen.getByLabelText("希望上限", { exact: false }) as HTMLInputElement)
				.value,
		).toBe("");
		expect(onPreviewRfqPrice).not.toHaveBeenCalled();
	});

	it("買家填入區間後取得試算，command 帶上 buyerRequestedRange 且沒有 pricingMode", async () => {
		const calls: RfqPricePreviewCommand[] = [];
		const onPreviewRfqPrice = vi.fn(async (command: RfqPricePreviewCommand) => {
			calls.push(command);
			return {
				ok: true,
				data: echoPreview(command),
			} as RfqCommandResult<RfqPricePreview>;
		});

		await renderAtStep2(onPreviewRfqPrice);
		await waitFor(() =>
			expect(screen.getByLabelText("希望下限", { exact: false })).toBeTruthy(),
		);

		fillRange("60", "75");
		fireEvent.click(screen.getByRole("button", { name: "取得無參考價試算" }));

		await waitFor(() => expect(calls.length).toBe(1));
		expect(calls[0].buyerRequestedRange).toEqual({
			lowerBoundAmount: "60",
			upperBoundAmount: "75",
		});
		expect(calls[0]).not.toHaveProperty("pricingMode");
	});

	it("欄位留白（partial 或全空）時，按鈕停用且不會呼叫 preview", async () => {
		const onPreviewRfqPrice = vi.fn(async (command: RfqPricePreviewCommand) => {
			return {
				ok: true,
				data: echoPreview(command),
			} as RfqCommandResult<RfqPricePreview>;
		});

		await renderAtStep2(onPreviewRfqPrice);
		await waitFor(() =>
			expect(screen.getByLabelText("希望下限", { exact: false })).toBeTruthy(),
		);

		fillRange("60", "");

		expect(
			screen.getByText(zhTW.errors.procurement.rangeIncomplete),
		).toBeTruthy();
		const button = screen.getByRole("button", {
			name: "取得無參考價試算",
		}) as HTMLButtonElement;
		expect(button.disabled).toBe(true);

		fireEvent.click(button);

		expect(onPreviewRfqPrice).not.toHaveBeenCalled();
	});

	it("回應的區間與送出的不一致時顯示錯誤，不採用該回應", async () => {
		const onPreviewRfqPrice = vi.fn(async () => {
			return {
				ok: true,
				data: preview(),
			} as RfqCommandResult<RfqPricePreview>;
		});

		await renderAtStep2(onPreviewRfqPrice);
		await waitFor(() =>
			expect(screen.getByLabelText("希望下限", { exact: false })).toBeTruthy(),
		);

		fillRange("60", "75");
		fireEvent.click(screen.getByRole("button", { name: "取得無參考價試算" }));

		await waitFor(() =>
			expect(
				screen.getByText(zhTW.errors.procurement.priceRangeMismatch),
			).toBeTruthy(),
		);
	});
});
