import { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
/** @vitest-environment jsdom */

import {
	cleanup,
	fireEvent,
	render as renderWithoutIntl,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import BuyerQuoteComparison from "../BuyerQuoteComparison";
import type {
	BuyerFacingSellerResponse,
	BuyerQuoteFailure,
	BuyerQuoteResult,
} from "../buyer-quote-contract";

const render = (ui: React.ReactElement) =>
	renderWithoutIntl(ui, { wrapper: IntlTestWrapper });

function buyerQuoteFailure(
	code: BuyerQuoteFailure["code"],
	detail: string,
): BuyerQuoteFailure {
	return { code, detail, retryable: false };
}

vi.mock("@/components/shared/Link", async () => {
	const ReactModule = await import("react");
	return {
		default: ReactModule.forwardRef<
			HTMLAnchorElement,
			React.AnchorHTMLAttributes<HTMLAnchorElement> & {
				href?: string;
				prefetch?: boolean;
				hardNavigation?: boolean;
			}
		>(({ prefetch: _p, hardNavigation: _h, href, ...props }, ref) =>
			ReactModule.createElement("a", { ...props, href, ref }),
		),
	};
});

vi.mock("@/lib/i18n/ui-text", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/lib/i18n/ui-text")>();
	return { ...actual, useUiText: () => actual.uiTextFor("zh-TW") };
});

afterEach(cleanup);

function response(
	overrides: Partial<BuyerFacingSellerResponse> = {},
	quoteOverrides: Partial<BuyerFacingSellerResponse["quote"]> = {},
): BuyerFacingSellerResponse {
	return {
		sellerResponseId: "1234567890123456788",
		sellerResponseVersion: "1234567890123456791",
		status: "SUBMITTED",
		payloadHash: "a".repeat(64),
		submittedAt: "2026-09-13T02:00:00Z",
		seller: {
			displayName: "範例好物合作社",
			partyType: "PLATFORM_SELLER",
			storeCode: "greenfield",
		},
		quote: {
			responseType: "MANUAL_QUOTE",
			specNote: "抽驗三件",
			offeredQuantity: 500,
			currency: "TWD",
			goodsAmount: "18000",
			shippingAmount: "0",
			taxAmount: "900",
			taxInclusionBasis: "TAX_EXCLUDED",
			totalAmount: "18900",
			handlingDays: "3",
			promisedDeliveryAt: "2026-09-20T02:00:00Z",
			validUntil: "2026-09-18T02:00:00Z",
			termsNote: "需自備棧板",
			deviationDisclosure: "",
			...quoteOverrides,
		},
		unit: Unit.PIECE,
		outsideBuyerRequestedRange: false,
		shortlisted: false,
		acceptability: "ACCEPTABLE",
		...overrides,
	};
}

function renderPanel(
	options: {
		responses?: BuyerFacingSellerResponse[];
		onToggleShortlist?: (
			target: { sellerResponseId: string; sellerResponseVersion: string },
			shortlisted: boolean,
		) => Promise<BuyerQuoteResult<boolean>>;
	} = {},
) {
	const onToggleShortlist =
		options.onToggleShortlist ??
		vi.fn(async (_target, shortlisted: boolean) => ({
			ok: true as const,
			data: shortlisted,
		}));
	render(
		React.createElement(BuyerQuoteComparison, {
			requestId: "request-1",
			conversationId: null,
			responses: options.responses ?? [response()],
			onToggleShortlist,
		}),
	);
	return { onToggleShortlist };
}

describe("比較清單", () => {
	it("只讓可接受的版本帶著詢價、回價與版本進結帳頁", () => {
		renderPanel({
			responses: [
				response(),
				response({
					sellerResponseId: "1234567890123456789",
					sellerResponseVersion: "1234567890123456792",
					acceptability: "SUPERSEDED",
				}),
			],
		});

		const links = screen.getAllByRole("link", { name: "接受並結帳" });
		expect(links).toHaveLength(1);
		const url = new URL(links[0].getAttribute("href") ?? "", "https://x");
		expect(url.pathname).toBe("/checkout");
		expect(Object.fromEntries(url.searchParams)).toEqual({
			request_id: "request-1",
			seller_response_id: response().sellerResponseId,
			version: response().sellerResponseVersion,
		});
	});

	it("每個 immutable 版本各一列，不可接受的版本仍留在清單裡", async () => {
		renderPanel({
			responses: [
				response(),
				response({
					sellerResponseId: "1234567890123456789",
					sellerResponseVersion: "1234567890123456792",
					acceptability: "SUPERSEDED",
					seller: {
						displayName: "豐田產地直送",
						partyType: "EXTERNAL_VENDOR",
						storeCode: "",
					},
				}),
			],
		});
		expect(screen.getByText("收到 2 份正式回價")).toBeTruthy();
		expect(screen.getByText("範例好物合作社")).toBeTruthy();
		expect(screen.getByText("豐田產地直送")).toBeTruthy();
		expect(screen.getByText("已被新版本取代")).toBeTruthy();
	});

	it("需求已變更的版本顯示原因", () => {
		renderPanel({
			responses: [response({ acceptability: "REQUEST_CHANGED" })],
		});
		expect(screen.getByText("需求已變更")).toBeTruthy();
	});

	it("處理天數在列表與明細都顯示為工作天", () => {
		renderPanel({ responses: [response({}, { handlingDays: "3" })] });
		const table = screen.getByRole("table");
		expect(
			within(table).getByRole("columnheader", { name: "處理天數" }),
		).toBeTruthy();
		expect(within(table).getByText("3 個工作天")).toBeTruthy();
		fireEvent.click(screen.getByRole("button", { name: "查看明細" }));
		expect(screen.getAllByText("處理天數")).toHaveLength(2);
		expect(screen.getAllByText("3 個工作天")).toHaveLength(2);
		expect(screen.queryByText("交期")).toBeNull();
	});

	it("單價是貨款除以數量，標「約」並帶單位", () => {
		renderPanel({ responses: [response()] });
		const table = screen.getByRole("table");
		expect(within(table).getByText("約 NT$36／件")).toBeTruthy();
		expect(within(table).getByText("500 件")).toBeTruthy();
		expect(document.body.textContent).not.toContain("UNIT_");
	});

	it("超出希望詢價區間只中性揭露", () => {
		renderPanel({
			responses: [response({ outsideBuyerRequestedRange: true })],
		});
		expect(screen.getByText("超出你的希望詢價區間")).toBeTruthy();
	});

	it("明細展開後可以看到單價與差異揭露", () => {
		renderPanel({ responses: [response()] });
		fireEvent.click(screen.getByRole("button", { name: "查看明細" }));
		expect(screen.queryByText("換算依據")).toBeNull();
		expect(screen.getByText("差異揭露")).toBeTruthy();
		expect(screen.getByText("條件備註")).toBeTruthy();
	});

	it("沒有回價時說清楚「已發布不等於已看到」", () => {
		renderPanel({ responses: [] });
		expect(screen.queryByRole("table")).toBeNull();
		expect(screen.getByText(/已發布不代表賣家已經看到或已經報價/)).toBeTruthy();
	});
});

describe("加入與移出比較", () => {
	it("送出的是這一列的 exact version，而且不需要冪等鍵", async () => {
		const { onToggleShortlist } = renderPanel();
		fireEvent.click(
			screen.getByRole("button", { name: "將 範例好物合作社 加入比較" }),
		);
		await waitFor(() => {
			expect(onToggleShortlist).toHaveBeenCalledWith(
				{
					sellerResponseId: "1234567890123456788",
					sellerResponseVersion: "1234567890123456791",
				},
				true,
			);
		});
	});

	it("失敗時顯示原因，不宣稱已更新", async () => {
		const onToggleShortlist = vi.fn(async () => ({
			ok: false as const,
			error: buyerQuoteFailure("SERVER_ERROR", "伺服器暫時無法完成這次操作"),
		}));
		renderPanel({ onToggleShortlist });
		fireEvent.click(
			screen.getByRole("button", { name: "將 範例好物合作社 加入比較" }),
		);
		expect(await screen.findByText("比較清單沒有更新")).toBeTruthy();
	});
});
