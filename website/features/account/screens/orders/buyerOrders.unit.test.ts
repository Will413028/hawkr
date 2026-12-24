// @vitest-environment jsdom

import { Code } from "@connectrpc/connect";
import { ErrorInfoSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import { http } from "msw";
import { NuqsTestingAdapter } from "nuqs/adapters/testing";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const navigation = vi.hoisted(() => ({ search: "" }));
vi.mock("next/navigation", async (original) => ({
	...(await original<typeof import("next/navigation")>()),
	useSearchParams: () => new URLSearchParams(navigation.search),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({
		href,
		children,
		prefetch: _prefetch,
		...rest
	}: {
		href: string;
		children: React.ReactNode;
		prefetch?: boolean;
	}) => React.createElement("a", { href, ...rest }, children),
}));
vi.mock("@/features/seller/components/SellerChatButton", () => ({
	default: ({ onOpen }: { onOpen?: () => void }) =>
		React.createElement("button", {
			type: "button",
			"data-testid": "seller-chat",
			onClick: onOpen,
		}),
}));
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "42", activeRole: "buyer" }),
}));

import PendingReviewsList from "@/features/account/screens/reviews/PendingReviewsList";
import { connectError, connectOk } from "@/tests/mocks/connect-response";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { server } from "@/tests/mocks/server";
import OrderDetailClient from "./OrderDetailClient";
import OrderPaymentCountdown from "./OrderPaymentCountdown";
import OrdersClient from "./OrdersClient";

afterEach(() => {
	cleanup();
	navigation.search = "";
	vi.useRealTimers();
});

const AT = "2026-12-22T04:00:00Z";
const money = (units: number) => ({
	currencyCode: "TWD",
	units: String(units),
});

function line(over: Record<string, unknown> = {}) {
	return {
		id: "line-1",
		productId: "p1",
		skuId: "s1",
		productTitle: "芭樂",
		skuName: "大顆",
		quantity: 2,
		unitPrice: money(300),
		lineTotal: money(600),
		reviewState: "ORDER_LINE_REVIEW_STATE_NOT_REVIEWABLE",
		...over,
	};
}

function detail(status: string, over: Record<string, unknown> = {}) {
	return {
		orderNo: "O7K1",
		status,
		source: "ORDER_SOURCE_CATALOG",
		store: { id: "3", name: "甲店", status: "STORE_CARD_STATUS_OPEN" },
		lines: [line()],
		amounts: {
			itemsSubtotal: money(600),
			shippingFee: money(60),
			discountAmount: money(0),
			payableAmount: money(660),
		},
		recipient: {
			name: "王小明",
			phone: "0912000000",
			address: {
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000030",
				addressLines: ["路 1 號"],
			},
		},
		timeline: {
			placedAt: AT,
			paymentDueAt: AT,
			handlingDueAt: AT,
			completionDueAt: AT,
		},
		...over,
	};
}

function listItem(orderNo: string, over: Record<string, unknown> = {}) {
	return {
		orderNo,
		status: "ORDER_STATUS_SHIPPED",
		store: { id: "3", name: "甲店", status: "STORE_CARD_STATUS_OPEN" },
		lines: [line({ id: `line-${orderNo}` })],
		payableAmount: money(660),
		placedAt: AT,
		paymentDueAt: AT,
		...over,
	};
}

type Handler = (body: Record<string, unknown>) => Response;

function serve(handlers: Record<string, Handler>) {
	const calls: Array<{ method: string; body: Record<string, unknown> }> = [];
	server.use(
		http.all(
			"*/hawkr.ordering.v1alpha1.OrderingAppService/:method",
			async ({ request, params }) => {
				const method = String(params.method);
				const query = new URL(request.url).searchParams.get("message");
				const body = JSON.parse(
					request.method === "GET" ? (query ?? "{}") : await request.text(),
				);
				calls.push({ method, body });
				const handler = handlers[method];
				return handler ? handler(body) : connectError(Code.Unimplemented);
			},
		),
	);
	return calls;
}

function mount(element: React.ReactElement) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	return render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(NuqsTestingAdapter, {
					searchParams: navigation.search,
					children: element,
				}),
			),
		),
	);
}

const mountDetail = () =>
	mount(React.createElement(OrderDetailClient, { orderNo: "O7K1" }));

const button = (name: string) => screen.queryByRole("button", { name });
const link = (name: string) => screen.queryByRole("link", { name });

describe("order detail states", () => {
	it.each([
		{
			state: "pending payment",
			order: detail("ORDER_STATUS_PENDING_PAYMENT"),
			banner: /尚未完成付款。請在 .+ 前付款，逾時訂單會自動取消。/,
			action: "前往付款",
		},
		{
			state: "paid",
			order: detail("ORDER_STATUS_PAID"),
			banner: /賣家預計於 .+ 前出貨。/,
			action: undefined,
		},
		{
			state: "shipped",
			order: detail("ORDER_STATUS_SHIPPED"),
			banner: /收到商品了嗎？未確認的話，訂單會在 .+ 自動完成。/,
			action: "確認收貨",
		},
		{
			state: "receipt confirmed",
			order: detail("ORDER_STATUS_SHIPPED", {
				timeline: {
					placedAt: AT,
					receiptConfirmedAt: AT,
					completionDueAt: AT,
				},
			}),
			banner: /已確認收貨（.+）。訂單將於 .+ 完成。/,
			action: undefined,
		},
	])("$state shows its banner and only its action", async (c) => {
		serve({ GetOrder: () => connectOk({ order: c.order }) });
		mountDetail();
		expect(await screen.findByText(c.banner)).toBeTruthy();
		for (const name of ["前往付款", "確認收貨"]) {
			const shown = (button(name) ?? link(name)) !== null;
			expect(shown, name).toBe(name === c.action);
		}
		if (c.action === "前往付款")
			expect(link(c.action)?.getAttribute("href")).toMatch(/\/orders\/O7K1$/);
		const cancellable = ["pending payment", "paid"].includes(c.state);
		expect(button("取消訂單") !== null).toBe(cancellable);
		expect(screen.queryByText("申請退換貨")).toBeNull();
	});

	it("completed with a reviewable line offers the review and no banner", async () => {
		serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_COMPLETED", {
						lines: [
							line({ reviewState: "ORDER_LINE_REVIEW_STATE_REVIEWABLE" }),
						],
					}),
				}),
		});
		mountDetail();
		expect(await screen.findByRole("link", { name: "評價商品" })).toBeTruthy();
		expect(screen.queryByRole("status")).toBeNull();
	});

	it.each([
		"ORDER_LINE_REVIEW_STATE_REVIEWED",
		"ORDER_LINE_REVIEW_STATE_NOT_REVIEWABLE",
	])("completed with %s offers no review", async (reviewState) => {
		serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_COMPLETED", {
						lines: [line({ reviewState })],
					}),
				}),
		});
		mountDetail();
		await screen.findByText("芭樂");
		expect(link("評價商品")).toBeNull();
	});

	it("cancelled shows the system reason from the catalog", async () => {
		serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_CANCELLED", {
						cancellation: {
							role: "ORDER_CANCELLATION_ROLE_SYSTEM",
							reason: "ORDER_CANCELLATION_REASON_HANDLING_OVERDUE",
							cancelledAt: AT,
						},
					}),
				}),
		});
		mountDetail();
		expect(await screen.findByText("賣家逾期未出貨")).toBeTruthy();
		expect(link("前往付款")).toBeNull();
		expect(button("確認收貨")).toBeNull();
	});

	it("a quote order has no product link or image and shows its unit", async () => {
		serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_PAID", {
						source: "ORDER_SOURCE_QUOTE",
						lines: [
							line({
								productId: "p1",
								skuId: "",
								quantity: 3,
								unitPrice: undefined,
								unit: "UNIT_KILOGRAM",
							}),
						],
					}),
				}),
		});
		mountDetail();
		const title = await screen.findByText("芭樂");
		const row = title.closest("li") as HTMLElement;
		expect(within(row).queryByRole("link")).toBeNull();
		expect(within(row).queryByRole("img")).toBeNull();
		expect(row.textContent).toContain("3 公斤");
		expect(document.body.textContent).toContain("臺北市大安區路 1 號");
	});

	it("not_found says the order does not exist and offers no retry", async () => {
		serve({ GetOrder: () => connectError(Code.NotFound) });
		mountDetail();
		expect(await screen.findByText("找不到訂單")).toBeTruthy();
		expect(button("重試")).toBeNull();
	});

	it("another failure offers a retry that loads the order", async () => {
		let attempts = 0;
		serve({
			GetOrder: () =>
				++attempts === 1
					? connectError(Code.Internal)
					: connectOk({ order: detail("ORDER_STATUS_PAID") }),
		});
		mountDetail();
		fireEvent.click(await screen.findByRole("button", { name: "重試" }));
		expect(await screen.findByText(/前出貨。/)).toBeTruthy();
	});

	it("confirming receipt calls ConfirmReceipt once and reloads the order", async () => {
		let confirmed = false;
		const calls = serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_SHIPPED", {
						timeline: {
							placedAt: AT,
							completionDueAt: AT,
							...(confirmed ? { receiptConfirmedAt: AT } : {}),
						},
					}),
				}),
			ConfirmReceipt: () => {
				confirmed = true;
				return connectOk({ orderNo: "O7K1" });
			},
		});
		mountDetail();
		fireEvent.click(await screen.findByRole("button", { name: "確認收貨" }));
		const dialog = await screen.findByRole("dialog", { name: "確認收貨？" });
		expect(calls.some((c) => c.method === "ConfirmReceipt")).toBe(false);
		fireEvent.click(within(dialog).getByRole("button", { name: "確認收貨" }));
		expect(await screen.findByText(/已確認收貨/)).toBeTruthy();
		expect(calls.filter((c) => c.method === "ConfirmReceipt")).toEqual([
			{ method: "ConfirmReceipt", body: { orderNo: "O7K1" } },
		]);
	});
});

describe("order list", () => {
	const counts = () => connectOk({ pendingPayment: "1", shipped: "2" });

	it("loads the next cursor page without repeating or dropping orders", async () => {
		const calls = serve({
			GetOrderStatusCounts: counts,
			ListOrders: (body) =>
				body.pageToken
					? connectOk({ orders: [listItem("B2")] })
					: connectOk({ orders: [listItem("A1")], nextPageToken: "next" }),
		});
		mount(React.createElement(OrdersClient));
		fireEvent.click(await screen.findByRole("button", { name: "載入更多" }));
		expect(await screen.findByText(/· B2/)).toBeTruthy();
		expect(screen.getAllByText(/· A1/)).toHaveLength(1);
		expect(screen.getAllByText(/· B2/)).toHaveLength(1);
		expect(button("載入更多")).toBeNull();
		expect(
			calls
				.filter((c) => c.method === "ListOrders")
				.map((c) => c.body.pageToken ?? ""),
		).toEqual(["", "next"]);
	});

	it("asks for the tab's status and labels the tabs with the counts", async () => {
		navigation.search = "?status=shipping";
		const calls = serve({
			GetOrderStatusCounts: counts,
			ListOrders: () => connectOk({ orders: [] }),
		});
		mount(React.createElement(OrdersClient));
		expect(await screen.findByText("已出貨沒有訂單")).toBeTruthy();
		expect(await screen.findByRole("link", { name: "已出貨2" })).toBeTruthy();
		expect(screen.getByRole("link", { name: "待付款1" })).toBeTruthy();
		expect(screen.getByRole("link", { name: "已取消" })).toBeTruthy();
		expect(calls.find((c) => c.method === "ListOrders")?.body.statuses).toEqual(
			["ORDER_STATUS_SHIPPED"],
		);
	});

	it("shows a retry when the list fails and recovers", async () => {
		let attempts = 0;
		serve({
			GetOrderStatusCounts: counts,
			ListOrders: () =>
				++attempts === 1
					? connectError(Code.Internal)
					: connectOk({ orders: [listItem("A1")] }),
		});
		mount(React.createElement(OrdersClient));
		fireEvent.click(await screen.findByRole("button", { name: "重試" }));
		expect(await screen.findByText(/· A1/)).toBeTruthy();
	});

	it("confirming from the drawer reloads the list and the counts", async () => {
		const calls = serve({
			GetOrderStatusCounts: counts,
			ListOrders: () => connectOk({ orders: [listItem("O7K1")] }),
			GetOrder: () => connectOk({ order: detail("ORDER_STATUS_SHIPPED") }),
			ConfirmReceipt: () => connectOk({ orderNo: "O7K1" }),
		});
		const count = (method: string) =>
			calls.filter((c) => c.method === method).length;
		mount(React.createElement(OrdersClient));
		fireEvent.click(await screen.findByRole("button", { name: /O7K1/ }));
		fireEvent.click(await screen.findByRole("button", { name: "確認收貨" }));
		const dialog = await screen.findByRole("dialog", { name: "確認收貨？" });
		const before = [count("ListOrders"), count("GetOrderStatusCounts")];
		fireEvent.click(within(dialog).getByRole("button", { name: "確認收貨" }));
		await waitFor(() => {
			expect(count("ListOrders")).toBeGreaterThan(before[0]);
			expect(count("GetOrderStatusCounts")).toBeGreaterThan(before[1]);
		});
	});
});

describe("pending reviews", () => {
	it("lists only the lines that can be reviewed, without reading orders one by one", async () => {
		const calls = serve({
			ListOrders: () =>
				connectOk({
					orders: [
						listItem("A1", {
							status: "ORDER_STATUS_COMPLETED",
							lines: [
								line({
									id: "a",
									productTitle: "可評",
									reviewState: "ORDER_LINE_REVIEW_STATE_REVIEWABLE",
								}),
								line({
									id: "b",
									productTitle: "已評",
									reviewState: "ORDER_LINE_REVIEW_STATE_REVIEWED",
								}),
							],
						}),
						listItem("B2", { status: "ORDER_STATUS_COMPLETED" }),
					],
				}),
		});
		mount(React.createElement(PendingReviewsList));
		expect(await screen.findByText("可評")).toBeTruthy();
		expect(screen.queryByText("已評")).toBeNull();
		expect(screen.getAllByRole("listitem")).toHaveLength(1);
		expect(calls.map((c) => c.method)).toEqual(["ListOrders"]);
		expect(calls[0].body.statuses).toEqual(["ORDER_STATUS_COMPLETED"]);
	});
});

describe("payment countdown", () => {
	it("counts down to the contract deadline and then says it is overdue", () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date(AT));
		render(
			React.createElement(
				IntlTestWrapper,
				null,
				React.createElement(OrderPaymentCountdown, {
					deadline: Date.parse(AT) + 24 * 60_000 + 10_000,
				}),
			),
		);
		expect(screen.getByText("付款剩餘 24:10")).toBeTruthy();
		act(() => {
			vi.advanceTimersByTime(11_000);
		});
		expect(screen.getByText("付款剩餘 23:59")).toBeTruthy();
		act(() => {
			vi.advanceTimersByTime(24 * 60_000);
		});
		expect(screen.getByText("已逾期，等待系統取消")).toBeTruthy();
	});
});

const statusInvalid = () =>
	connectError(Code.FailedPrecondition, "order status", [
		{
			desc: ErrorInfoSchema,
			value: {
				reason: ErrorReason[ErrorReason.ORDER_STATUS_INVALID],
				domain: "hawkr",
			},
		},
	]);

describe("buyer cancellation", () => {
	const openDialog = async () => {
		fireEvent.click(await screen.findByRole("button", { name: "取消訂單" }));
		return within(await screen.findByRole("dialog"));
	};
	const submit = (dialog: ReturnType<typeof within>) =>
		fireEvent.click(dialog.getByRole("button", { name: "取消訂單" }));

	function serveCancel(
		before: string,
		cancel: () => Response | Promise<Response>,
		after: Record<string, unknown>,
	) {
		let sent = false;
		return serve({
			GetOrder: () => connectOk({ order: sent ? after : detail(before) }),
			CancelOrder: () => {
				sent = true;
				return cancel() as Response;
			},
		});
	}

	const cancelled = (refund?: Record<string, unknown>) =>
		detail("ORDER_STATUS_CANCELLED", {
			cancellation: {
				reason: "ORDER_CANCELLATION_REASON_BUYER_REQUESTED",
				cancelledAt: AT,
			},
			...(refund ? { refunds: [refund] } : {}),
		});

	it("cancels a paid order and shows the refund", async () => {
		const calls = serveCancel(
			"ORDER_STATUS_PAID",
			() => connectOk({ orderNo: "O7K1" }),
			cancelled({
				state: "ORDER_REFUND_STATE_IN_PROGRESS",
				amount: money(660),
			}),
		);
		mountDetail();
		const dialog = await openDialog();
		expect(
			dialog.getByText("NT$ 660 會全額退回原付款方式。取消後無法復原。"),
		).toBeTruthy();
		submit(dialog);
		expect((await screen.findAllByText("退款處理中")).length).toBe(2);
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(calls.filter((c) => c.method === "CancelOrder")).toEqual([
			{ method: "CancelOrder", body: { orderNo: "O7K1" } },
		]);
	});

	it.each([
		["ORDER_REFUND_STATE_REFUNDED", "已退款 NT$ 660"],
		["ORDER_REFUND_STATE_NOT_COMPLETED", "退款未完成，請聯絡客服"],
	])("shows %s in the cancellation block", async (state, text) => {
		serve({
			GetOrder: () =>
				connectOk({ order: cancelled({ state, amount: money(660) }) }),
		});
		mountDetail();
		expect(await screen.findByText(text)).toBeTruthy();
	});

	it("warns that unpaid orders of the same checkout go too", async () => {
		serve({
			GetOrder: () =>
				connectOk({ order: detail("ORDER_STATUS_PENDING_PAYMENT") }),
		});
		mountDetail();
		const dialog = await openDialog();
		expect(
			dialog.getByText("同一次結帳中尚未付款的訂單會一併取消。"),
		).toBeTruthy();
		expect(dialog.queryByText(/退回原付款方式/)).toBeNull();
	});

	it("does not promise a refund for a zero amount order", async () => {
		serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_PAID", {
						amounts: {
							itemsSubtotal: money(600),
							shippingFee: money(0),
							discountAmount: money(600),
							payableAmount: money(0),
						},
					}),
				}),
		});
		mountDetail();
		const dialog = await openDialog();
		expect(dialog.getByText("取消後無法復原。")).toBeTruthy();
		expect(dialog.queryByText(/退/)).toBeNull();
	});

	it("cannot be dismissed while submitting", async () => {
		serve({
			GetOrder: () => connectOk({ order: detail("ORDER_STATUS_PAID") }),
			CancelOrder: () => new Promise<Response>(() => {}) as unknown as Response,
		});
		mountDetail();
		const dialog = await openDialog();
		submit(dialog);
		const busy = (await dialog.findByRole("button", {
			name: /送出中/,
		})) as HTMLButtonElement;
		expect(busy.disabled).toBe(true);
		expect(
			(dialog.getByRole("button", { name: "先不要" }) as HTMLButtonElement)
				.disabled,
		).toBe(true);
	});

	it.each([
		["ORDER_STATUS_SHIPPED", "賣家已經出貨，無法取消。收到後可申請退貨。"],
		["ORDER_STATUS_CANCELLED", "訂單已經取消。"],
	])("explains an order that became %s", async (status, text) => {
		serveCancel("ORDER_STATUS_PAID", statusInvalid, detail(status));
		mountDetail();
		const dialog = await openDialog();
		submit(dialog);
		expect(await dialog.findByText(text)).toBeTruthy();
		expect(dialog.queryByRole("button", { name: "取消訂單" })).toBeNull();
	});

	it("keeps the dialog and offers a refresh when the result is unknown", async () => {
		const calls = serveCancel(
			"ORDER_STATUS_PAID",
			() => connectError(Code.Unavailable),
			cancelled(),
		);
		mountDetail();
		const dialog = await openDialog();
		submit(dialog);
		expect(
			await dialog.findByText(
				"無法確認是否送出成功。請重新整理查看，再決定要不要重送。",
				{},
				{ timeout: 5000 },
			),
		).toBeTruthy();
		const reads = calls.filter((c) => c.method === "GetOrder").length;
		fireEvent.click(dialog.getByRole("button", { name: "重新整理" }));
		expect(await dialog.findByText("訂單已經取消。")).toBeTruthy();
		expect(calls.filter((c) => c.method === "GetOrder").length).toBe(reads + 1);
	});

	it("sends a paid quote order to the seller instead of a button", async () => {
		serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_PAID", { source: "ORDER_SOURCE_QUOTE" }),
				}),
		});
		mountDetail();
		expect(
			await screen.findByText(
				"這是依你的需求報價的訂單，付款後請聯絡賣家取消。",
			),
		).toBeTruthy();
		expect(screen.getAllByTestId("seller-chat").length).toBe(2);
		expect(button("取消訂單")).toBeNull();
	});

	it("stops offering cancel when a pending quote order turns out paid", async () => {
		const quote = { source: "ORDER_SOURCE_QUOTE" };
		let paid = false;
		serve({
			GetOrder: () =>
				connectOk({
					order: detail(
						paid ? "ORDER_STATUS_PAID" : "ORDER_STATUS_PENDING_PAYMENT",
						quote,
					),
				}),
			CancelOrder: () => {
				paid = true;
				return statusInvalid();
			},
		});
		mountDetail();
		const dialog = await openDialog();
		submit(dialog);
		expect(
			await dialog.findByText(
				"這是依你的需求報價的訂單，付款後請聯絡賣家取消。",
			),
		).toBeTruthy();
		expect(dialog.getByTestId("seller-chat")).toBeTruthy();
		expect(dialog.queryByRole("button", { name: "取消訂單" })).toBeNull();
		expect(dialog.queryByText(/退回原付款方式/)).toBeNull();
		fireEvent.click(dialog.getByTestId("seller-chat"));
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
	});

	it("labels the refund in the list", async () => {
		serve({
			ListOrders: () =>
				connectOk({
					orders: [
						listItem("O1", {
							status: "ORDER_STATUS_CANCELLED",
							refunds: [
								{
									state: "ORDER_REFUND_STATE_NOT_COMPLETED",
									amount: money(660),
								},
							],
						}),
					],
				}),
		});
		mount(React.createElement(OrdersClient));
		expect(await screen.findByText("退款未完成")).toBeTruthy();
	});
});

describe("order detail after the personal data was cleared", () => {
	it("keeps the district and tracking number and says the rest was removed", async () => {
		serve({
			GetOrder: () =>
				connectOk({
					order: detail("ORDER_STATUS_COMPLETED", {
						recipient: {
							address: { regionCode: "TW", locality: "63000030" },
						},
						shipments: [{ carrier: "CARRIER_BLACK_CAT", trackingNo: "TRK-9" }],
						personalDataClearedAt: AT,
					}),
				}),
		});
		mountDetail();
		expect(
			await screen.findByText("收件資料已超過保存期限，已清除。"),
		).toBeTruthy();
		expect(screen.getByText("臺北市大安區")).toBeTruthy();
		expect(screen.getByText("TRK-9")).toBeTruthy();
		expect(screen.queryByText("收件人")).toBeNull();
		expect(screen.queryByText("電話")).toBeNull();
	});

	it("keeps the recipient on an order that was not cleared", async () => {
		serve({
			GetOrder: () => connectOk({ order: detail("ORDER_STATUS_COMPLETED") }),
		});
		mountDetail();
		expect(await screen.findByText("王小明")).toBeTruthy();
		expect(screen.getByText("電話")).toBeTruthy();
		expect(screen.queryByText("收件資料已超過保存期限，已清除。")).toBeNull();
	});
});
