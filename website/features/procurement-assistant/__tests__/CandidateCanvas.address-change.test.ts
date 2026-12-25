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
import { withAppRouter } from "@/tests/mocks/app-router";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import CandidateCanvas from "../CandidateCanvas";
import RfqDraftFlow from "../RfqDraftFlow";

vi.mock("@/lib/hooks/useAddresses", () => ({
	useAddresses: () => ({
		addresses: [
			{
				id: "8",
				receiverName: "王小明",
				receiverPhone: "0912345678",
				regionCode: "TW",
				administrativeArea: "68000",
				locality: "68000010",
				addressLines: ["中正路 1 號"],
				isDefault: true,
			},
		],
		enabledRegionCodes: ["TW"],
		loading: false,
	}),
}));

const render = (ui: React.ReactElement) =>
	renderWithoutIntl(ui, { wrapper: IntlTestWrapper });

afterEach(cleanup);

const slots = {
	item: "帆布袋",
	quantity: 100,
	unit: Unit.PIECE,
	deliveryArea: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
	},
};

const candidate = {
	candidateId: "seller-green",
	displayName: "範例好物合作社",
	matchedFacts: [],
	unverifiableFacts: [],
	factsAsOf: "2026-08-14T12:00:00Z",
	selected: true,
};

type ChangeArea = NonNullable<
	React.ComponentProps<typeof RfqDraftFlow>["addressChange"]
>["onChange"];

function draftProps(
	onChange: ChangeArea,
	extra: Partial<React.ComponentProps<typeof RfqDraftFlow>> = {},
): React.ComponentProps<typeof RfqDraftFlow> {
	return {
		requestId: "req-1",
		revisionId: "rev-1",
		candidateSetId: "set-1",
		slots,
		buyerCurrencyCode: "TWD",
		candidates: [candidate],
		onBackToCandidates: () => {},
		onReturnToConversation: () => {},
		onPreviewRfqPrice: vi.fn(),
		onPreviewRfqPublication: vi.fn(),
		onExecuteRfqPublication: vi.fn(),
		onRefreshSnapshot: async () => true,
		approvalEnabled: true,
		addressChange: {
			returnPath: "/account/messages/assistant/procurement?requestId=req-1",
			pending: false,
			onChange,
		},
		...extra,
	};
}

const changeButton = () =>
	screen.getByRole("button", { name: "變更配送地區" }) as HTMLButtonElement;

describe("詢價草稿變更配送地區", () => {
	it("從地址簿帶入時只把地區與顯示名稱交出去", async () => {
		const onChange = vi.fn(async () => {});
		render(
			withAppRouter(React.createElement(RfqDraftFlow, draftProps(onChange))),
		);
		fireEvent.click(changeButton());
		fireEvent.click(screen.getByRole("button", { name: "從地址簿帶入" }));
		expect(
			screen.getByRole("link", { name: "新增收件地址" }).getAttribute("href"),
		).toBe(
			"/account/addresses/new?redirect=/account/messages/assistant/procurement%3FrequestId%3Dreq-1",
		);
		fireEvent.click(screen.getByRole("button", { name: /王小明/ }));
		await waitFor(() =>
			expect(onChange).toHaveBeenCalledWith(
				{
					regionCode: "TW",
					administrativeArea: "68000",
					locality: "68000010",
				},
				"桃園市桃園區",
			),
		);
	});

	it("沒有配送地區時仍能選", () => {
		render(
			withAppRouter(
				React.createElement(
					RfqDraftFlow,
					draftProps(async () => {}, {
						slots: { ...slots, deliveryArea: undefined },
					}),
				),
			),
		);
		expect(changeButton().disabled).toBe(false);
		fireEvent.click(changeButton());
		fireEvent.click(screen.getByRole("button", { name: "從地址簿帶入" }));
		expect(screen.getByRole("button", { name: /王小明/ })).toBeTruthy();
	});

	it.each([
		["已發布", { published: true }],
		[
			"送出中",
			{
				addressChange: {
					returnPath: "/x",
					pending: true,
					onChange: async () => {},
				},
			},
		],
	])("%s 時按鈕停用", (_case, extra) => {
		render(
			React.createElement(
				RfqDraftFlow,
				draftProps(async () => {}, extra),
			),
		);
		expect(changeButton().disabled).toBe(true);
	});

	it("需求換了修訂，先前的試算作廢、草稿留在第一步", async () => {
		const onPreviewRfqPrice = vi.fn(async () => ({
			ok: true as const,
			data: {
				buyerRequestedRange: {
					lowerBoundAmount: "58",
					upperBoundAmount: "70",
				},
				quoteTotalRange: null,
				buyerCurrencyCode: "TWD",
			},
		}));
		const canvas = (revisionId: string) =>
			React.createElement(CandidateCanvas, {
				candidateSet: {
					requestId: "req-1",
					runId: "run-1",
					candidateSetId: "set-1",
					status: "SUCCEEDED",
					failureReason: 0,
					candidates: [candidate],
				},
				publishedPublication: null,
				buyerCurrencyCode: "TWD",
				candidatesStale: false,
				pendingSelectionCandidateIds: new Set<string>(),
				onToggleSelection: () => {},
				onOpenCandidate: () => {},
				onRetrySearch: () => {},
				requestId: "req-1",
				revisionId,
				conversationId: null,
				slots,
				onReturnToConversation: () => {},
				onInteractionLockChange: () => {},
				onPreviewRfqPrice: onPreviewRfqPrice as never,
				onPreviewRfqPublication: vi.fn(),
				onExecuteRfqPublication: vi.fn(),
				onRefreshSnapshot: async () => true,
				rfqPriceRangeEnabled: true,
				rfqApprovalEnabled: true,
				addressChange: {
					returnPath: "/x",
					pending: false,
					onChange: async () => {},
				},
			});
		const view = render(canvas("rev-1"));
		fireEvent.click(screen.getByRole("button", { name: /確認價格|詢價/ }));
		fireEvent.click(screen.getByRole("button", { name: "查看預計名單" }));
		fireEvent.click(screen.getByRole("button", { name: "取得價格範圍" }));
		fireEvent.change(screen.getByLabelText("希望下限", { exact: false }), {
			target: { value: "58" },
		});
		fireEvent.change(screen.getByLabelText("希望上限", { exact: false }), {
			target: { value: "70" },
		});
		fireEvent.click(screen.getByRole("button", { name: "取得無參考價試算" }));
		await waitFor(() => expect(onPreviewRfqPrice).toHaveBeenCalled());

		view.rerender(canvas("rev-2"));

		expect(changeButton()).toBeTruthy();
		expect(screen.queryByLabelText("希望下限", { exact: false })).toBeNull();
	});
});
