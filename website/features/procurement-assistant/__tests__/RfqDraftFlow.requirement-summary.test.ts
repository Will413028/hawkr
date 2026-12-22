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
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import RfqDraftFlow from "../RfqDraftFlow";
import type { RfqCommandResult, RfqPricePreview } from "../rfq-price-contract";

const render = (ui: React.ReactElement) =>
	renderWithoutIntl(ui, { wrapper: IntlTestWrapper });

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

function preview(overrides: Partial<RfqPricePreview> = {}): RfqPricePreview {
	return {
		buyerRequestedRange: {
			lowerBoundAmount: "58",
			upperBoundAmount: "70",
		},
		quoteTotalRange: null,
		...overrides,
	} as RfqPricePreview;
}

async function renderAtStep2(data: RfqPricePreview) {
	render(
		React.createElement(RfqDraftFlow, {
			requestId: "1234567890123456788",
			revisionId: "1234567890123456791",
			candidateSetId: "candidate-set-unit",
			slots: baseSlots,
			buyerCurrencyCode: "TWD",
			candidates: [
				{
					candidateId: "seller-green",
					displayName: "範例好物合作社",
					matchedFacts: [],
					unverifiableFacts: [],
					factsAsOf: "2026-08-14T12:00:00Z",
					selected: false,
				},
			],
			onBackToCandidates: () => {},
			onReturnToConversation: () => {},
			onPreviewRfqPrice: vi.fn(
				async () => ({ ok: true, data }) as RfqCommandResult<RfqPricePreview>,
			),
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
	fireEvent.change(screen.getByLabelText("希望下限", { exact: false }), {
		target: { value: "58" },
	});
	fireEvent.change(screen.getByLabelText("希望上限", { exact: false }), {
		target: { value: "70" },
	});
	fireEvent.click(screen.getByRole("button", { name: "取得無參考價試算" }));
}

describe("RfqDraftFlow — P-01 頂部需求摘要", () => {
	it("顯示品項、數量、配送地區，不顯示品相", async () => {
		await renderAtStep2(preview());

		await waitFor(() => {
			expect(screen.getByText("希望詢價區間")).toBeTruthy();
		});
		expect(screen.getByText("100 件")).toBeTruthy();
		expect(screen.getByText("臺北市大安區")).toBeTruthy();
		expect(screen.queryByText("品相")).toBeNull();
		expect(screen.queryByText("買家尚未指定")).toBeNull();
	});
});
