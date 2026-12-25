// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import {
	AfterSaleSchema,
	OrderRefundSchema,
	OrderRefundState,
	ReturnRequestStatus,
	SellerOrderSchema,
	SellerRefundSchema,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const env = vi.hoisted(() => ({
	entry: undefined as unknown,
	summary: undefined as unknown,
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ children }: { children: React.ReactNode }) =>
		React.createElement("a", null, children),
}));
vi.mock("@/components/shared/AppImage", () => ({
	default: ({ alt }: { alt: string }) =>
		React.createElement("img", { alt, src: "data:," }),
}));
vi.mock("@/components/shared/SellerPageShell", () => ({
	SellerPageShell: ({
		children,
		subtitle,
	}: {
		children: React.ReactNode;
		subtitle?: React.ReactNode;
	}) => React.createElement("div", null, subtitle, children),
}));
vi.mock("@/lib/hooks/useAfterSales", () => ({
	useBuyerAfterSale: () => ({
		afterSale: env.entry,
		loading: false,
		error: null,
		retry: vi.fn(),
	}),
	useAfterSaleCapability: () => ({
		canHandle: true,
		suspended: false,
		delegated: false,
	}),
	useRefreshBuyerAfterSales: () => vi.fn(),
	useBuyerAfterSaleList: () => ({
		entries: [{ summary: env.summary, store: undefined }],
		loading: false,
		error: null,
		retry: vi.fn(),
		hasMore: false,
		loadingMore: false,
		loadMore: vi.fn(),
	}),
	useRefreshSellerAfterSales: () => vi.fn(),
	useWithdrawAfterSale: () => ({ reset: vi.fn() }),
	useShipReturn: () => ({ reset: vi.fn() }),
	useExtendReturnConfirmation: () => ({ reset: vi.fn(), error: null }),
}));
vi.mock("@/features/seller-center/orders/AfterSaleDialogs", () => ({
	ApproveReturnDialog: () => null,
	ConfirmActionDialog: () => null,
	ConfirmReceiptDialog: () => null,
	RejectDialog: () => null,
}));

import AfterSaleDetailClient from "@/features/account/screens/after-sales/AfterSaleDetailClient";
import AfterSalesListClient from "@/features/account/screens/after-sales/AfterSalesListClient";
import HelpPage from "@/features/account/screens/help/HelpPage";
import AfterSaleSellerSection from "@/features/seller-center/orders/AfterSaleSellerSection";
import { AfterSalesTabBody } from "@/features/seller-center/orders/AfterSalesTabBody";
import { faqCategoriesFor } from "@/lib/content/help";
import zhTW from "@/messages/zh-TW.json";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { afterSaleSteps } from "./components/AfterSaleProgress";
import AfterSaleSummaryCard from "./components/AfterSaleSummaryCard";
import RefundList from "./components/RefundList";

afterEach(cleanup);

const mount = (element: React.ReactElement) =>
	render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				QueryClientProvider,
				{ client: new QueryClient() },
				element,
			),
		),
	);

const refund = (state: OrderRefundState) =>
	create(OrderRefundSchema, {
		state,
		amount: { currencyCode: "TWD", units: BigInt(60) },
	});

const received = (state: OrderRefundState, extra: object = {}) =>
	create(AfterSaleSchema, {
		id: "1",
		orderNo: "O1",
		detail: {
			case: "returnRequest",
			value: {
				status: ReturnRequestStatus.RECEIVED,
				shortRefundReason: "包裝拆封",
				refundAmount: { currencyCode: "TWD", units: BigInt(60) },
				refund: refund(state),
				...extra,
			},
		},
	});

describe("refund text follows the refund state", () => {
	it("does not call a seller refund in progress refunded, and keeps the note apart", () => {
		const running = refund(OrderRefundState.IN_PROGRESS);
		mount(
			React.createElement(RefundList, {
				refunds: [running],
				sellerRefunds: [
					create(SellerRefundSchema, {
						id: "9",
						amount: running.amount,
						reason: "補償",
						refund: running,
					}),
				],
			}),
		);
		expect(screen.getAllByText("退款處理中")).toHaveLength(1);
		expect(screen.getByText("賣家說明：補償")).toBeTruthy();
		expect(screen.queryByText(/已退款/)).toBeNull();
	});

	it("shows the buyer the state of a partial refund beside the deduction note", () => {
		env.entry = received(OrderRefundState.NOT_COMPLETED);
		mount(React.createElement(AfterSaleDetailClient, { afterSaleId: "1" }));
		expect(screen.getByText(/^退款未完成/)).toBeTruthy();
		expect(screen.getByText("賣家說明：包裝拆封")).toBeTruthy();
		expect(screen.queryByText(/已退款 NT/)).toBeNull();
	});

	it("stops the refund step when the refund was canceled", () => {
		expect(
			afterSaleSteps(received(OrderRefundState.REVOKED)).map(
				(step) => step.state,
			),
		).toEqual(["done", "done", "failed"]);
	});

	it("marks the refund step by the refund state and drops the ship step without a shipment", () => {
		expect(
			afterSaleSteps(received(OrderRefundState.IN_PROGRESS)).map(
				(step) => `${step.key}:${step.state}`,
			),
		).toEqual([
			"progressRequested:done",
			"progressApproved:done",
			"progressRefunded:current",
		]);
		const shipped = afterSaleSteps(
			received(OrderRefundState.NOT_COMPLETED, {
				shippedBackAt: { seconds: BigInt(1) },
			}),
		);
		expect(shipped.map((step) => step.state)).toEqual([
			"done",
			"done",
			"done",
			"failed",
		]);
	});
});

describe("what the seller is shown", () => {
	it("keeps the failure and a retry visible above loaded after-sales", () => {
		const retry = vi.fn();
		mount(
			React.createElement(AfterSalesTabBody, {
				list: {
					entries: [
						{
							summary: {
								id: "1",
								orderNo: "O1",
								status: { case: "returnStatus", value: 1 },
							},
						},
					],
					error: new Error("boom"),
					loading: false,
					loadingMore: false,
					hasMore: true,
					retry,
				} as never,
				openDetail: vi.fn(),
			}),
		);
		expect(screen.getByRole("alert")).toBeTruthy();
		fireEvent.click(screen.getByRole("button", { name: "重試" }));
		expect(retry).toHaveBeenCalled();
		expect(screen.getByText("O1")).toBeTruthy();
	});

	it("shows the seller's inspection photos without an empty buyer grid", () => {
		const entry = received(OrderRefundState.REFUNDED, {
			evidence: [{ id: "e1", role: 2, url: "/api/files/e1" }],
		});
		mount(
			React.createElement(AfterSaleSellerSection, {
				order: create(SellerOrderSchema, {
					orderNo: "O1",
					afterSales: [entry],
				}),
			}),
		);
		expect(screen.getByRole("img")).toBeTruthy();
		expect(screen.getByText(zhTW.afterSales.inspectionPhotos)).toBeTruthy();
		expect(screen.queryByText(zhTW.afterSales.noPhotos)).toBeNull();
	});
});

describe("help page", () => {
	it("explains returns with the same text as the FAQ", () => {
		mount(React.createElement(HelpPage, { locale: "zh-TW" }));
		const apply = faqCategoriesFor("zh-TW")
			.flatMap((category) => category.items)
			.find((item) => item.id === "apply");
		expect(screen.getByText(apply?.a ?? "")).toBeTruthy();
		expect(screen.queryByText(/申請退換貨/)).toBeNull();
	});
});

const AFTER_SALE_REMOVED = "售後內容已超過保存期限，已清除。";
const clearedAt = { seconds: BigInt(1) };
const clearedReturn = (id: string) =>
	create(AfterSaleSchema, {
		id,
		orderNo: "O1",
		personalDataClearedAt: clearedAt,
		detail: {
			case: "returnRequest",
			value: { status: ReturnRequestStatus.REJECTED, rejectReason: "逾期" },
		},
	});

describe("after-sales whose personal data was cleared", () => {
	it("tells the buyer instead of showing an empty description and photo grid", () => {
		env.entry = clearedReturn("1");
		mount(React.createElement(AfterSaleDetailClient, { afterSaleId: "1" }));
		expect(screen.getByText(AFTER_SALE_REMOVED)).toBeTruthy();
		expect(screen.queryByText(zhTW.afterSales.noPhotos)).toBeNull();
	});

	it("tells the buyer for a not-received report too", () => {
		env.entry = create(AfterSaleSchema, {
			id: "1",
			orderNo: "O1",
			personalDataClearedAt: clearedAt,
			detail: { case: "notReceivedReport", value: {} },
		});
		mount(React.createElement(AfterSaleDetailClient, { afterSaleId: "1" }));
		expect(screen.getByText(AFTER_SALE_REMOVED)).toBeTruthy();
	});

	it("says nothing about removal for an after-sale that was not cleared", () => {
		env.entry = received(OrderRefundState.REFUNDED);
		mount(React.createElement(AfterSaleDetailClient, { afterSaleId: "1" }));
		expect(screen.queryByText(AFTER_SALE_REMOVED)).toBeNull();
		expect(screen.getByText(zhTW.afterSales.noPhotos)).toBeTruthy();
	});

	it("tells the seller once however many after-sales the order has", () => {
		mount(
			React.createElement(AfterSaleSellerSection, {
				order: create(SellerOrderSchema, {
					orderNo: "O1",
					personalDataClearedAt: clearedAt,
					afterSales: [clearedReturn("1"), clearedReturn("2")],
				}),
			}),
		);
		expect(screen.getAllByText(AFTER_SALE_REMOVED)).toHaveLength(1);
	});

	it.each([
		{
			name: "lapsed after approval",
			status: ReturnRequestStatus.LAPSED,
			shipBackDueAt: clearedAt,
			states: ["done", "done", "failed", "upcoming"],
		},
		{
			name: "rejected without approval",
			status: ReturnRequestStatus.REJECTED,
			shipBackDueAt: undefined,
			states: ["done", "failed", "upcoming", "upcoming"],
		},
		{
			name: "withdrawn without approval",
			status: ReturnRequestStatus.WITHDRAWN,
			shipBackDueAt: undefined,
			states: ["done", "failed", "upcoming", "upcoming"],
		},
	])("draws the same progress before and after clearing: $name", (c) => {
		const value = { status: c.status, shipBackDueAt: c.shipBackDueAt };
		const approved = c.shipBackDueAt !== undefined;
		const before = create(AfterSaleSchema, {
			detail: {
				case: "returnRequest",
				value: {
					...value,
					returnAddress: approved ? { receiverName: "店" } : undefined,
				},
			},
		});
		const after = create(AfterSaleSchema, {
			personalDataClearedAt: clearedAt,
			detail: { case: "returnRequest", value },
		});
		for (const entry of [before, after]) {
			expect(afterSaleSteps(entry).map((step) => step.state)).toEqual(c.states);
		}
	});
});

describe("an after-sale whose refund was canceled", () => {
	const revoked = () => ({
		...received(OrderRefundState.REVOKED),
		refundRevoked: true,
	});
	const summary = {
		id: "1",
		orderNo: "O1",
		type: 1,
		status: {
			case: "returnStatus",
			value: ReturnRequestStatus.RECEIVED,
		},
		refundRevoked: true,
	};

	it("says so on the buyer list", () => {
		env.summary = summary;
		mount(React.createElement(AfterSalesListClient));
		expect(screen.getByText("退款已取消")).toBeTruthy();
		expect(screen.queryByText("已退款")).toBeNull();
	});

	it("says so on the order summary card", () => {
		mount(React.createElement(AfterSaleSummaryCard, { entry: revoked() }));
		expect(screen.getByText(/· 退款已取消$/)).toBeTruthy();
		expect(screen.queryByText(/已退款/)).toBeNull();
	});

	it("says so beside the order number on the detail page", () => {
		env.entry = revoked();
		mount(React.createElement(AfterSaleDetailClient, { afterSaleId: "1" }));
		expect(screen.getAllByText("退款已取消")).toHaveLength(3);
		expect(screen.getAllByRole("listitem").at(-1)?.textContent).toMatch(
			/退款已取消$/,
		);
		expect(screen.queryByText("已退款")).toBeNull();
	});

	it("says so in the seller's section heading", () => {
		mount(
			React.createElement(AfterSaleSellerSection, {
				order: create(SellerOrderSchema, {
					orderNo: "O1",
					afterSales: [revoked()],
				}),
			}),
		);
		expect(screen.getByRole("heading").textContent).toMatch(/· 退款已取消$/);
	});

	it("says so on the seller's tab", () => {
		mount(
			React.createElement(AfterSalesTabBody, {
				list: {
					entries: [{ summary }],
					error: null,
					loading: false,
					loadingMore: false,
					hasMore: false,
					retry: vi.fn(),
				} as never,
				openDetail: vi.fn(),
			}),
		);
		expect(screen.getByText("退款已取消")).toBeTruthy();
		expect(screen.queryByText("已退款")).toBeNull();
	});
});
