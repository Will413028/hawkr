// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { Code } from "@connectrpc/connect";
import { BadRequestSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { OrderRecipientSchema } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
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

const env = vi.hoisted(() => ({
	fulfill: true,
	contract: true,
	suspended: false,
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
vi.mock("@/lib/auth/context", async (original) => ({
	...(await original<typeof import("@/lib/auth/context")>()),
	useAuth: () => ({
		status: "signedIn",
		hasSeller: true,
		identity: { suspension: env.suspended ? {} : undefined },
	}),
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7", activeRole: "seller" }),
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({
		data: {
			store: { id: "11" },
			capabilities: [
				{
					capability: SellerCapability.ORDER_FULFILL,
					active: env.fulfill,
				},
				{
					capability: SellerCapability.ORDER_CONTRACT,
					active: env.contract,
				},
			],
		},
	}),
}));
vi.mock("./SellerOrderDetailDrawer", () => ({ default: () => null }));
vi.mock("@/lib/csv/export", () => ({ downloadCsv: vi.fn() }));

import OrderShippingInfo from "@/features/orders/components/OrderShippingInfo";
import { downloadCsv } from "@/lib/csv/export";
import { connectError, connectOk } from "@/tests/mocks/connect-response";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { server } from "@/tests/mocks/server";
import OrderDetailClient from "./OrderDetailClient";
import SellerOrdersPage from "./SellerOrdersPage";

afterEach(() => {
	cleanup();
	env.fulfill = true;
	env.contract = true;
	env.suspended = false;
});

const AT = "2026-12-22T04:00:00Z";
const DUE = "2026-12-25T15:59:00Z";
const money = (units: number) => ({
	currencyCode: "TWD",
	units: String(units),
});
const recipient = {
	name: "王小明",
	phone: "0912000000",
	address: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
		addressLines: ["路 1 號"],
	},
};
const catalogLine = {
	id: "line-1",
	productId: "p1",
	skuId: "s1",
	productTitle: "芭樂",
	skuName: "大",
	unit: "UNIT_BOX",
	quantity: 2,
	unitPrice: money(300),
	lineTotal: money(600),
};
const quoteLine = {
	id: "line-q",
	productTitle: "客製禮盒",
	unit: "UNIT_PACK",
	quantity: 5,
	lineTotal: money(900),
};

function row(
	orderNo: string,
	status = "ORDER_STATUS_PAID",
	over: Record<string, unknown> = {},
) {
	return {
		orderNo,
		status,
		buyer: { buyerId: "88", displayName: "買家甲" },
		recipient,
		lines: [catalogLine],
		payableAmount: money(660),
		placedAt: AT,
		paidAt: AT,
		...(status === "ORDER_STATUS_PAID" ? { handlingDueAt: DUE } : {}),
		...over,
	};
}

function order(status: string, over: Record<string, unknown> = {}) {
	return {
		orderNo: "O7K1",
		status,
		source: "ORDER_SOURCE_CATALOG",
		buyer: { buyerId: "88", displayName: "買家甲" },
		lines: [catalogLine],
		amounts: {
			itemsSubtotal: money(600),
			shippingFee: money(60),
			discountAmount: money(0),
			payableAmount: money(660),
		},
		recipient,
		timeline: { placedAt: AT, paidAt: AT, handlingDueAt: DUE },
		...over,
	};
}

type Body = Record<string, unknown>;
type Handler = (body: Body) => Response;

function serve(handlers: Record<string, Handler>) {
	const calls: Array<{ method: string; body: Body }> = [];
	server.use(
		http.all(
			/\/hawkr\.(ordering|seller)\.v1alpha1\.(OrderingAppService|SellerAppService)\//,
			async ({ request }) => {
				const url = new URL(request.url);
				const method = url.pathname.split("/").at(-1) ?? "";
				const body = JSON.parse(
					request.method === "GET"
						? (url.searchParams.get("message") ?? "{}")
						: await request.text(),
				);
				calls.push({ method, body });
				const handler = handlers[method];
				return handler ? handler(body) : connectError(Code.Unimplemented);
			},
		),
	);
	return calls;
}

const counts = () =>
	connectOk({ pendingShipment: "3", inProgress: "4", closed: "5" });

function mount(element: React.ReactElement, search = "") {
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
					searchParams: search,
					hasMemory: true,
					children: element,
				}),
			),
		),
	);
}

const mountList = () => mount(React.createElement(SellerOrdersPage));
const mountDetail = () =>
	mount(
		React.createElement(OrderDetailClient, { orderNo: "O7K1", bare: true }),
	);
const table = () => within(screen.getByRole("table"));
const listCalls = (calls: Array<{ method: string; body: Body }>) =>
	calls.filter((c) => c.method === "ListSellerOrders").map((c) => c.body);
const tab = (name: RegExp) => screen.getByRole("tab", { name });

describe("seller order list", () => {
	it("exports plain numbers for the amount", async () => {
		serve({
			ListSellerOrders: () =>
				connectOk({
					orders: [row("O1", undefined, { payableAmount: money(1660) })],
				}),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		fireEvent.click(screen.getByRole("button", { name: /匯出/ }));
		await waitFor(() => expect(downloadCsv).toHaveBeenCalled());
		const [, rows] = vi.mocked(downloadCsv).mock.calls[0];
		expect(rows[1][6]).toBe("1660");
	});

	it("a paid order shows its handling deadline and a ship button", async () => {
		serve({
			ListSellerOrders: () => connectOk({ orders: [row("O1")] }),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		expect(await screen.findByRole("table")).toBeTruthy();
		await waitFor(() =>
			expect(table().getByText(/待出貨·12\/25 23:59前/)).toBeTruthy(),
		);
		expect(table().getByRole("button", { name: "出貨" })).toBeTruthy();
	});

	it.each([
		["ORDER_STATUS_SHIPPED", "已出貨"],
		["ORDER_STATUS_COMPLETED", "已完成"],
		["ORDER_STATUS_CANCELLED", "已取消"],
	])("%s shows its status without deadline or ship", async (status, label) => {
		serve({
			ListSellerOrders: () => connectOk({ orders: [row("O1", status)] }),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		expect(table().getByText(label)).toBeTruthy();
		expect(screen.queryByRole("button", { name: "出貨" })).toBeNull();
		expect(screen.queryByText(/前$/)).toBeNull();
	});

	it("a quote order line without unit price or sku still renders", async () => {
		serve({
			ListSellerOrders: () =>
				connectOk({
					orders: [row("Q1", "ORDER_STATUS_PAID", { lines: [quoteLine] })],
				}),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("Q1");
		expect(table().getByText("客製禮盒")).toBeTruthy();
		expect(table().getByText(/^5 /)).toBeTruthy();
	});

	it("takes tab counts and total from the counts read, not the loaded page", async () => {
		serve({
			ListSellerOrders: () => connectOk({ orders: [row("O1")] }),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		expect(await screen.findByText("共 12 筆訂單")).toBeTruthy();
		expect(tab(/待出貨/).textContent).toContain("3");
		expect(tab(/已出貨/).textContent).toContain("4");
		expect(tab(/已結束/).textContent).toContain("5");
	});

	it("loads the next page by token without repeating or dropping rows", async () => {
		const calls = serve({
			ListSellerOrders: (body) =>
				body.pageToken === "p2"
					? connectOk({ orders: [row("O3")] })
					: connectOk({
							orders: [row("O1"), row("O2")],
							nextPageToken: "p2",
						}),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		fireEvent.click(screen.getAllByRole("button", { name: "載入更多" })[0]);
		await screen.findAllByText("O3");
		for (const no of ["O1", "O2", "O3"]) {
			expect(table().getAllByText(no)).toHaveLength(1);
		}
		expect(listCalls(calls).map((b) => b.pageToken ?? "")).toEqual(["", "p2"]);
		await waitFor(() =>
			expect(screen.queryByRole("button", { name: "載入更多" })).toBeNull(),
		);
	});

	it("switching the filter and back starts again from page one", async () => {
		const calls = serve({
			ListSellerOrders: (body) => {
				const statuses = body.statuses as string[];
				if (statuses[0] !== "ORDER_STATUS_PAID") {
					return connectOk({ orders: [row("S1", "ORDER_STATUS_SHIPPED")] });
				}
				return body.pageToken === "p2"
					? connectOk({ orders: [row("O2")] })
					: connectOk({ orders: [row("O1")], nextPageToken: "p2" });
			},
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		fireEvent.click(screen.getAllByRole("button", { name: "載入更多" })[0]);
		await screen.findAllByText("O2");
		fireEvent.click(tab(/已出貨/));
		await screen.findAllByText("S1");
		const before = listCalls(calls).length;
		fireEvent.click(tab(/待出貨/));
		await screen.findAllByText("O1");
		await waitFor(() => expect(listCalls(calls)).toHaveLength(before + 1));
		expect(listCalls(calls).at(-1)?.pageToken ?? "").toBe("");
		expect(screen.queryByText("O2")).toBeNull();
	});

	it("a failed list read offers retry", async () => {
		let fail = true;
		serve({
			ListSellerOrders: () =>
				fail ? connectError(Code.Internal) : connectOk({ orders: [row("O1")] }),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		const retry = await screen.findByRole("button", { name: "重試" });
		fail = false;
		fireEvent.click(retry);
		expect((await screen.findAllByText("O1")).length).toBeGreaterThan(0);
	});

	it("without the fulfil capability there is no ship button", async () => {
		env.fulfill = false;
		serve({
			ListSellerOrders: () => connectOk({ orders: [row("O1")] }),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		expect(screen.queryByRole("button", { name: "出貨" })).toBeNull();
	});

	it("a suspended account sees the ship button disabled", async () => {
		env.suspended = true;
		serve({
			ListSellerOrders: () => connectOk({ orders: [row("O1")] }),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		const button = table().getByRole("button", {
			name: "出貨",
		}) as HTMLButtonElement;
		expect(button.disabled).toBe(true);
	});
});

const earnings = () => connectOk({ netAmount: money(0) });

describe("seller order detail", () => {
	it("shows the recipient as returned, with region names, and the ship deadline", async () => {
		serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		expect(await screen.findByText(/0912000000/)).toBeTruthy();
		expect(screen.getByText(/臺中市|台中市|高雄市|臺北市/)).toBeTruthy();
		expect(screen.getByText(/請在 .+ 前出貨|前出貨/)).toBeTruthy();
		expect(screen.getByRole("button", { name: "填寫出貨資訊" })).toBeTruthy();
		expect(screen.getByRole("button", { name: "取消訂單" })).toBeTruthy();
		expect(screen.queryByText(/售後/)).toBeNull();
	});

	it("offers copy for the recipient phone and address", async () => {
		const writeText = vi.fn(async () => {});
		Object.defineProperty(navigator, "clipboard", {
			configurable: true,
			value: { writeText },
		});
		serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		const copyNextTo = async (text: RegExp) => {
			const value = await screen.findByText(text);
			fireEvent.click(
				within(value.closest("dd") as HTMLElement).getByRole("button", {
					name: "複製",
				}),
			);
		};
		await copyNextTo(/^0912000000$/);
		await copyNextTo(/路 1 號/);
		expect(writeText.mock.calls).toEqual([
			["0912000000"],
			[expect.stringContaining("路 1 號")],
		]);
	});

	it("shipping info has no contact copy unless asked", () => {
		mount(
			React.createElement(OrderShippingInfo, {
				recipient: create(OrderRecipientSchema, {
					name: "王小明",
					phone: "0912000000",
				}),
				recipientRemoved: false,
				shippingOptionName: "",
				shipments: [],
			}),
		);
		expect(screen.getByText("0912000000")).toBeTruthy();
		expect(screen.queryByRole("button", { name: "複製" })).toBeNull();
	});

	it("shows the expected amount and why before the order completes", async () => {
		serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: () =>
				connectOk({
					netAmount: money(0),
					outstandingAmount: money(600),
					holdReason: "EARNINGS_HOLD_REASON_ORDER_NOT_COMPLETED",
				}),
		});
		mountDetail();
		expect(await screen.findByText("預計轉入 NT$ 600")).toBeTruthy();
		expect(screen.getByText("訂單完成後撥款")).toBeTruthy();
		expect(screen.queryByText(/待轉入/)).toBeNull();
	});

	it("shows the payout in the settlement currency", async () => {
		const usd = (units: number, nanos = 0) => ({
			currencyCode: "USD",
			units: String(units),
			nanos,
		});
		serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: () =>
				connectOk({
					netAmount: usd(0),
					outstandingAmount: usd(18, 500_000_000),
					holdReason: "EARNINGS_HOLD_REASON_ORDER_NOT_COMPLETED",
				}),
		});
		mountDetail();
		expect(await screen.findByText(/^預計轉入 .*18\.50$/)).toBeTruthy();
	});

	it("shows what has to be recovered when the outstanding amount is negative", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({ order: order("ORDER_STATUS_COMPLETED") }),
			GetMyOrderEarnings: () =>
				connectOk({
					netAmount: money(600),
					outstandingAmount: money(-600),
				}),
		});
		mountDetail();
		expect(await screen.findByText("待收回 NT$ 600")).toBeTruthy();
		expect(screen.queryByText(/待轉入/)).toBeNull();
		expect(screen.queryByText(/預計轉入/)).toBeNull();
	});

	it("does not promise a payout for a cancelled order", async () => {
		const earningsRead = vi.fn(() =>
			connectOk({
				netAmount: money(0),
				outstandingAmount: money(600),
				holdReason: "EARNINGS_HOLD_REASON_ORDER_NOT_COMPLETED",
			}),
		);
		serve({
			GetSellerOrder: () =>
				connectOk({ order: order("ORDER_STATUS_CANCELLED") }),
			GetMyOrderEarnings: earningsRead,
		});
		mountDetail();
		expect(await screen.findByText("芭樂")).toBeTruthy();
		expect(screen.queryByText("訂單完成後撥款")).toBeNull();
		expect(earningsRead).not.toHaveBeenCalled();
	});

	it("renders a quote order", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({
					order: order("ORDER_STATUS_SHIPPED", {
						source: "ORDER_SOURCE_QUOTE",
						lines: [quoteLine],
					}),
				}),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		expect(await screen.findByText("客製禮盒")).toBeTruthy();
		expect(screen.queryByRole("button", { name: "填寫出貨資訊" })).toBeNull();
	});

	it("without the fulfil capability there is no ship entry", async () => {
		env.fulfill = false;
		serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		await screen.findByText("芭樂");
		expect(screen.queryByRole("button", { name: "填寫出貨資訊" })).toBeNull();
	});

	it("says not found without a retry", async () => {
		serve({ GetSellerOrder: () => connectError(Code.NotFound) });
		mountDetail();
		expect(await screen.findByRole("alert")).toBeTruthy();
		expect(screen.queryByRole("button", { name: "重試" })).toBeNull();
	});

	it("shows expected and outstanding amounts after release", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({ order: order("ORDER_STATUS_COMPLETED") }),
			GetMyOrderEarnings: () =>
				connectOk({
					netAmount: money(500),
					outstandingAmount: money(120),
					holdReason: "EARNINGS_HOLD_REASON_PROCESSING",
				}),
		});
		mountDetail();
		expect(await screen.findByText(/NT\$ 620/)).toBeTruthy();
		expect(screen.getByText(/NT\$ 120/)).toBeTruthy();
	});

	it.each([
		[
			"holds the share of an open dispute",
			{ status: "PAYMENT_DISPUTE_STATUS_OPEN", amount: money(30) },
			"買家向銀行提出爭議，爭議金額 NT$ 30。如果買家勝訴，會從這筆訂單扣回，最多扣到你實際收到的金額。",
		],
		[
			"says it is confirming the amount before one is allocated",
			{ status: "PAYMENT_DISPUTE_STATUS_OPEN" },
			"買家向銀行提出爭議，平台正在確認金額。",
		],
		[
			"says the money stays with the seller after a win",
			{ status: "PAYMENT_DISPUTE_STATUS_WON" },
			"銀行爭議已結束，款項歸你。",
		],
		[
			"says what is deducted after a loss",
			{ status: "PAYMENT_DISPUTE_STATUS_LOST", amount: money(30) },
			"銀行爭議已結束，買家勝訴，爭議金額 NT$ 30。款項會從這筆訂單扣回，最多扣到你實際收到的金額。",
		],
		[
			"says it is confirming the amount of a lost dispute without one",
			{ status: "PAYMENT_DISPUTE_STATUS_LOST" },
			"買家向銀行提出爭議，平台正在確認金額。",
		],
		[
			"says the platform covers an absorbed dispute and deducts nothing",
			{ status: "PAYMENT_DISPUTE_STATUS_LOST", platformAbsorbed: true },
			"銀行爭議由平台承擔，不影響你的收入。",
		],
	])("%s", async (_name, dispute, line) => {
		serve({
			GetSellerOrder: () =>
				connectOk({ order: order("ORDER_STATUS_COMPLETED") }),
			GetMyOrderEarnings: () =>
				connectOk({ netAmount: money(0), disputes: [dispute] }),
		});
		mountDetail();
		expect(await screen.findByText(line)).toBeTruthy();
		if (!line.includes("扣回")) {
			expect(screen.queryByText(/從這筆訂單扣回/)).toBeNull();
		}
	});

	it("shows one line for each dispute even when they read the same", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({ order: order("ORDER_STATUS_COMPLETED") }),
			GetMyOrderEarnings: () =>
				connectOk({
					netAmount: money(0),
					disputes: [
						{ status: "PAYMENT_DISPUTE_STATUS_WON" },
						{ status: "PAYMENT_DISPUTE_STATUS_WON" },
					],
				}),
		});
		mountDetail();
		expect(
			await screen.findAllByText("銀行爭議已結束，款項歸你。"),
		).toHaveLength(2);
	});

	it("a failed net amount read keeps the order and offers retry", async () => {
		let fail = true;
		serve({
			GetSellerOrder: () =>
				connectOk({ order: order("ORDER_STATUS_COMPLETED") }),
			GetMyOrderEarnings: () =>
				fail
					? connectError(Code.Internal)
					: connectOk({ netAmount: money(500) }),
		});
		mountDetail();
		const retry = await screen.findByRole("button", { name: "重試" });
		expect(screen.getByText("芭樂")).toBeTruthy();
		fail = false;
		fireEvent.click(retry);
		expect(await screen.findByText(/NT\$ 500/)).toBeTruthy();
	});
});

describe("owner order pages keep the full recipient", () => {
	it("offers export, the buyer message and the customer link in the list", async () => {
		serve({
			ListSellerOrders: () => connectOk({ orders: [row("O1")] }),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await waitFor(() => expect(table().getByText("O1")).toBeTruthy());
		expect(screen.getByRole("button", { name: /匯出/ })).toBeTruthy();
		expect(
			table().getByRole("link", { name: "買家甲" }).getAttribute("href"),
		).toBe("/seller-center/customers/88");
		fireEvent.click(table().getByRole("button", { name: "更多操作" }));
		expect(screen.getByRole("menuitem", { name: "聯絡買家" })).toBeTruthy();
	});

	it("offers no buyer message in the list for an order that was never paid", async () => {
		serve({
			ListSellerOrders: () =>
				connectOk({
					orders: [
						row("O1", "ORDER_STATUS_PENDING_PAYMENT", { paidAt: undefined }),
					],
				}),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await waitFor(() => expect(table().getByText("O1")).toBeTruthy());
		fireEvent.click(table().getByRole("button", { name: "更多操作" }));
		expect(screen.getByRole("menuitem", { name: "查看詳情" })).toBeTruthy();
		expect(screen.queryByRole("menuitem", { name: "聯絡買家" })).toBeNull();
	});

	it("offers no buyer message on the detail of an order that was never paid", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({
					order: order("ORDER_STATUS_PENDING_PAYMENT", {
						timeline: { placedAt: AT },
					}),
				}),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		expect(await screen.findByText("王小明")).toBeTruthy();
		expect(screen.getByRole("link", { name: /電話聯絡/ })).toBeTruthy();
		expect(screen.queryByRole("button", { name: "傳送訊息" })).toBeNull();
	});

	it("shows call, message, product link and payout without a reveal", async () => {
		const calls = serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		expect(await screen.findByText("王小明")).toBeTruthy();
		expect(
			screen.getByRole("link", { name: /電話聯絡/ }).getAttribute("href"),
		).toBe("tel:0912000000");
		expect(screen.getByRole("button", { name: "傳送訊息" })).toBeTruthy();
		expect(screen.getByRole("link", { name: "芭樂" })).toBeTruthy();
		expect(screen.queryByRole("button", { name: "顯示收件資料" })).toBeNull();
		await waitFor(() =>
			expect(calls.map((c) => c.method)).toContain("GetMyOrderEarnings"),
		);
		expect(calls.map((c) => c.method)).not.toContain("RevealRecipientContact");
	});
});

describe("ship dialog", () => {
	async function openDialog() {
		fireEvent.click(
			await screen.findByRole("button", { name: "填寫出貨資訊" }),
		);
		return within(await screen.findByRole("dialog"));
	}

	it("sends the input and then shows the shipped order", async () => {
		let shipped = false;
		const calls = serve({
			GetSellerOrder: () =>
				connectOk({
					order: order(shipped ? "ORDER_STATUS_SHIPPED" : "ORDER_STATUS_PAID"),
				}),
			ShipOrder: () => {
				shipped = true;
				return connectOk({ orderNo: "O7K1", status: "ORDER_STATUS_SHIPPED" });
			},
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		const dialog = await openDialog();
		fireEvent.change(dialog.getByLabelText("追蹤號碼"), {
			target: { value: "TN123" },
		});
		fireEvent.click(dialog.getByRole("button", { name: "確認出貨" }));
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(await screen.findByText("已出貨")).toBeTruthy();
		expect(calls.find((c) => c.method === "ShipOrder")?.body).toEqual({
			orderNo: "O7K1",
			trackingNo: "TN123",
			requestId: expect.stringMatching(
				/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/,
			),
		});
	});

	it("shows the server's field error and sends the same input on retry", async () => {
		let attempts = 0;
		const calls = serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			ShipOrder: () => {
				attempts += 1;
				return connectError(Code.InvalidArgument, "invalid", [
					{
						desc: BadRequestSchema,
						value: {
							fieldViolations: [
								{
									field: "tracking_no",
									description: "invalid",
									localizedMessage: {
										locale: "zh-TW",
										message: "追蹤號碼格式不正確",
									},
								},
							],
						},
					},
				]);
			},
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		const dialog = await openDialog();
		const input = dialog.getByLabelText("追蹤號碼");
		fireEvent.change(input, { target: { value: "BAD" } });
		fireEvent.click(dialog.getByRole("button", { name: "確認出貨" }));
		await waitFor(() => expect(attempts).toBe(1));
		await waitFor(() =>
			expect(
				(dialog.getByRole("button", { name: "確認出貨" }) as HTMLButtonElement)
					.disabled,
			).toBe(false),
		);
		fireEvent.click(dialog.getByRole("button", { name: "確認出貨" }));
		await waitFor(() => expect(attempts).toBe(2));
		const sent = calls.filter((c) => c.method === "ShipOrder");
		expect(sent[0].body).toEqual(sent[1].body);
		expect(dialog.getByText("追蹤號碼格式不正確")).toBeTruthy();
		fireEvent.change(input, { target: { value: "TN456" } });
		fireEvent.click(dialog.getByRole("button", { name: "確認出貨" }));
		await waitFor(() => expect(attempts).toBe(3));
		const ids = calls
			.filter((c) => c.method === "ShipOrder")
			.map((c) => (c.body as { requestId: string }).requestId);
		expect(ids[2]).not.toBe(ids[1]);
	});
});

describe("seller cancellation", () => {
	const openCancel = async () => {
		fireEvent.click(await screen.findByRole("button", { name: "取消訂單" }));
		return within(await screen.findByRole("dialog"));
	};
	const reason = (dialog: ReturnType<typeof within>) =>
		dialog.getByLabelText("取消原因（買家看得到）");
	const send = (dialog: ReturnType<typeof within>) =>
		fireEvent.click(dialog.getByRole("button", { name: "取消訂單" }));

	it("requires a reason within the limit", async () => {
		const calls = serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		const dialog = await openCancel();
		expect(dialog.getByText("會全額退款給買家。")).toBeTruthy();
		expect(dialog.queryByText(/退款金額/)).toBeNull();
		expect(dialog.queryByText(/以店家名義執行/)).toBeNull();
		fireEvent.change(reason(dialog), { target: { value: "  \u3000 " } });
		send(dialog);
		expect(await dialog.findByText("請填寫取消原因")).toBeTruthy();
		fireEvent.change(reason(dialog), { target: { value: "缺".repeat(501) } });
		send(dialog);
		expect(await dialog.findByText("取消原因最多 500 字。")).toBeTruthy();
		expect(calls.filter((c) => c.method === "CancelSellerOrder")).toEqual([]);
	});

	it("sends the reason and shows the cancelled order with its refund", async () => {
		let cancelled = false;
		const calls = serve({
			GetSellerOrder: () =>
				connectOk({
					order: cancelled
						? order("ORDER_STATUS_CANCELLED", {
								cancellation: {
									reason: "ORDER_CANCELLATION_REASON_SELLER_CANCELLED",
									remark: "缺貨",
									cancelledAt: AT,
								},
								refunds: [
									{
										state: "ORDER_REFUND_STATE_REFUNDED",
										amount: money(660),
									},
								],
							})
						: order("ORDER_STATUS_PAID"),
				}),
			GetMyOrderEarnings: earnings,
			CancelSellerOrder: () => {
				cancelled = true;
				return connectOk({ orderNo: "O7K1" });
			},
		});
		mountDetail();
		const dialog = await openCancel();
		fireEvent.change(reason(dialog), { target: { value: "缺貨" } });
		send(dialog);
		expect(await screen.findByText("已退款 NT$ 660")).toBeTruthy();
		expect(screen.getByText("缺貨")).toBeTruthy();
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(
			calls.filter((c) => c.method === "CancelSellerOrder").map((c) => c.body),
		).toEqual([
			{
				orderNo: "O7K1",
				remark: "缺貨",
				requestId: expect.stringMatching(/^[0-9a-f-]{36}$/),
			},
		]);
	});

	it("keeps the typed reason and offers a refresh when the result is unknown", async () => {
		serve({
			GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
			GetMyOrderEarnings: earnings,
			CancelSellerOrder: () => connectError(Code.Unavailable),
		});
		mountDetail();
		const dialog = await openCancel();
		fireEvent.change(reason(dialog), { target: { value: "缺貨" } });
		send(dialog);
		expect(
			await dialog.findByRole(
				"button",
				{ name: "重新整理" },
				{ timeout: 5000 },
			),
		).toBeTruthy();
		expect((reason(dialog) as HTMLTextAreaElement).value).toBe("缺貨");
	});

	it.each([
		{ name: "contract", fulfill: true, contract: false, shown: false },
		{ name: "fulfil", fulfill: false, contract: true, shown: true },
	])(
		"without the $name capability the cancel button is shown: $shown",
		async (c) => {
			env.fulfill = c.fulfill;
			env.contract = c.contract;
			serve({
				GetSellerOrder: () => connectOk({ order: order("ORDER_STATUS_PAID") }),
				GetMyOrderEarnings: earnings,
			});
			mountDetail();
			await screen.findByText(/0912000000/);
			expect(screen.queryByRole("button", { name: "取消訂單" }) !== null).toBe(
				c.shown,
			);
			expect(
				screen.queryByRole("button", { name: "填寫出貨資訊" }) !== null,
			).toBe(c.fulfill);
		},
	);

	it("does not promise a refund for a zero amount order", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({
					order: order("ORDER_STATUS_PAID", {
						amounts: {
							itemsSubtotal: money(600),
							shippingFee: money(0),
							discountAmount: money(600),
							payableAmount: money(0),
						},
					}),
				}),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		const dialog = await openCancel();
		expect(reason(dialog)).toBeTruthy();
		expect(dialog.queryByText(/退款/)).toBeNull();
	});

	it("labels the refund in the list", async () => {
		serve({
			ListSellerOrders: () =>
				connectOk({
					orders: [
						row("O1", "ORDER_STATUS_CANCELLED", {
							refunds: [
								{
									state: "ORDER_REFUND_STATE_IN_PROGRESS",
									amount: money(660),
								},
							],
						}),
					],
				}),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		expect(table().getByText("退款處理中")).toBeTruthy();
	});
});

describe("seller-initiated refund", () => {
	const shipped = () =>
		order("ORDER_STATUS_SHIPPED", {
			refunds: [{ state: "ORDER_REFUND_STATE_REFUNDED", amount: money(100) }],
		});

	it("caps at what is left and keeps the request id until the content changes", async () => {
		const calls = serve({
			GetSellerOrder: () => connectOk({ order: shipped() }),
			RefundSellerOrder: () => connectError(Code.Unavailable),
		});
		mountDetail();
		fireEvent.click(await screen.findByRole("button", { name: "退款給買家" }));
		const dialog = within(await screen.findByRole("dialog"));
		const sent = () =>
			calls.filter((c) => c.method === "RefundSellerOrder").map((c) => c.body);
		const send = () =>
			fireEvent.click(dialog.getByRole("button", { name: "確認退款" }));
		const reason = () => dialog.getByLabelText("退款原因（買家看得到）");

		expect(dialog.getAllByText(/560/).length).toBeGreaterThan(0);
		expect(dialog.queryByText("以店家名義執行，並記錄你的身分。")).toBeNull();
		send();
		expect(await dialog.findByText("請填寫退款原因")).toBeTruthy();
		expect(sent()).toEqual([]);

		const settled = async (before: number) => {
			await waitFor(() => expect(sent().length).toBeGreaterThan(before), {
				timeout: 10000,
			});
			await dialog.findByRole(
				"button",
				{ name: "重新整理" },
				{ timeout: 10000 },
			);
		};
		const keys = () => new Set(sent().map((body) => body.requestId));

		fireEvent.change(reason(), { target: { value: "補償" } });
		send();
		await settled(0);
		const first = sent().length;
		send();
		await settled(first);
		expect(keys().size).toBe(1);

		const second = sent().length;
		fireEvent.change(reason(), { target: { value: "少了一件" } });
		send();
		await settled(second);
		expect(keys().size).toBe(2);
	}, 60000);

	it("keeps the request id across reopening after an unknown result, once the order is re-read", async () => {
		let readable = true;
		const calls = serve({
			GetSellerOrder: () =>
				readable
					? connectOk({ order: shipped() })
					: connectError(Code.Unavailable),
			RefundSellerOrder: () => {
				readable = false;
				return connectError(Code.Unavailable);
			},
		});
		mountDetail();
		const open = async () => {
			fireEvent.click(
				await screen.findByRole("button", { name: "退款給買家" }),
			);
			return within(await screen.findByRole("dialog"));
		};
		const sent = () =>
			calls.filter((c) => c.method === "RefundSellerOrder").map((c) => c.body);
		const submit = (dialog: ReturnType<typeof within>) =>
			dialog.getByRole("button", { name: "確認退款" }) as HTMLButtonElement;
		const fill = (dialog: ReturnType<typeof within>) =>
			fireEvent.change(dialog.getByLabelText("退款原因（買家看得到）"), {
				target: { value: "補償" },
			});

		let dialog = await open();
		fill(dialog);
		fireEvent.click(submit(dialog));
		await waitFor(() => expect(sent().length).toBeGreaterThan(0), {
			timeout: 20000,
		});
		await dialog.findByRole("button", { name: "重新整理" }, { timeout: 20000 });
		fireEvent.click(dialog.getByRole("button", { name: "取消" }));
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

		dialog = await open();
		fill(dialog);
		const before = sent().length;
		expect(submit(dialog).disabled).toBe(true);
		fireEvent.click(submit(dialog));
		expect(sent()).toHaveLength(before);

		readable = true;
		fireEvent.click(dialog.getByRole("button", { name: "重新整理" }));
		await waitFor(() => expect(submit(dialog).disabled).toBe(false), {
			timeout: 20000,
		});
		fireEvent.click(submit(dialog));
		await waitFor(() => expect(sent().length).toBeGreaterThan(before), {
			timeout: 20000,
		});
		expect(new Set(sent().map((body) => body.requestId)).size).toBe(1);
	}, 90000);

	it("is not offered once the order is fully refunded", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({
					order: order("ORDER_STATUS_SHIPPED", {
						refunds: [
							{ state: "ORDER_REFUND_STATE_REFUNDED", amount: money(660) },
						],
					}),
				}),
		});
		mountDetail();
		await screen.findByText(/0912000000/);
		expect(screen.queryByRole("button", { name: "退款給買家" })).toBeNull();
	});
});

const RECIPIENT_REMOVED = "收件資料已超過保存期限，已清除。";
const removedRecipient = {
	address: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
	},
};

describe("seller views of an order whose personal data was cleared", () => {
	it("exports the removed label for the name and phone of cleared orders only", async () => {
		serve({
			ListSellerOrders: () =>
				connectOk({
					orders: [
						row("O1", "ORDER_STATUS_COMPLETED", {
							recipient: removedRecipient,
							personalDataClearedAt: AT,
						}),
						row("O2", "ORDER_STATUS_COMPLETED"),
					],
				}),
			GetSellerOrderStatusCounts: counts,
		});
		mountList();
		await screen.findAllByText("O1");
		fireEvent.click(screen.getByRole("button", { name: /匯出/ }));
		await waitFor(() => expect(downloadCsv).toHaveBeenCalled());
		const [, rows] = vi.mocked(downloadCsv).mock.lastCall ?? ["", []];
		expect(rows[1].slice(2, 4)).toEqual(["已清除", "已清除"]);
		expect(rows[2].slice(2, 4)).toEqual(["王小明", "0912000000"]);
	});

	it("keeps the district, says why, and offers no contact actions or note", async () => {
		serve({
			GetSellerOrder: () =>
				connectOk({
					order: order("ORDER_STATUS_COMPLETED", {
						recipient: removedRecipient,
						personalDataClearedAt: AT,
					}),
				}),
			GetMyOrderEarnings: earnings,
		});
		mountDetail();
		expect(await screen.findByText(RECIPIENT_REMOVED)).toBeTruthy();
		expect(screen.getByText("臺北市大安區")).toBeTruthy();
		expect(screen.queryByText("收件人")).toBeNull();
		expect(screen.queryByText("電話")).toBeNull();
		expect(screen.queryByRole("link", { name: /撥打/ })).toBeNull();
		expect(screen.queryByText("買家備註")).toBeNull();
	});
});
