// @vitest-environment jsdom

import { Code } from "@connectrpc/connect";
import {
	BadRequestSchema,
	ErrorInfoSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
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
	useAuth: () => ({ status: "guest", hasSeller: false }),
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: null, activeRole: null }),
}));

import OrderDetailClient from "@/features/seller-center/orders/OrderDetailClient";
import SellerOrdersPage from "@/features/seller-center/orders/SellerOrdersPage";
import {
	type DelegationCapability,
	SellerDataScopeProvider,
} from "@/lib/seller-data/scope";
import { withAppRouter } from "@/tests/mocks/app-router";
import { connectError, connectOk } from "@/tests/mocks/connect-response";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { server } from "@/tests/mocks/server";
import { createDelegatedScope } from "./state/delegated-scope";

afterEach(cleanup);

const SESSION_ID = "0196a2b0-0000-7000-8000-000000000001";
const READ_AND_FULFILL: DelegationCapability[] = [
	Capability.ORDERS_READ,
	Capability.ORDERS_FULFILL,
];
const AT = "2026-12-22T04:00:00Z";
const money = (units: number) => ({
	currencyCode: "TWD",
	units: String(units),
});
const line = {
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
const recipientOf = (name: string, phone: string, street: string) => ({
	name,
	phone,
	address: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
		addressLines: [street],
	},
});
const hidden = recipientOf("王遮罩", "遮罩電話", "遮罩地址");
const full = recipientOf("王小明", "0912000000", "路 1 號");

function order(orderNo: string, over: Record<string, unknown> = {}) {
	return {
		orderNo,
		status: "ORDER_STATUS_PAID",
		source: "ORDER_SOURCE_CATALOG",
		buyer: { buyerId: "88", displayName: "買家甲" },
		lines: [line],
		amounts: {
			itemsSubtotal: money(600),
			shippingFee: money(60),
			discountAmount: money(0),
			payableAmount: money(660),
		},
		recipient: hidden,
		timeline: { placedAt: AT, paidAt: AT },
		...over,
	};
}

type Body = Record<string, unknown>;
type Handler = (body: Body) => Response | Promise<Response>;

function serve(handlers: Record<string, Handler> = {}) {
	const calls: Array<{ method: string; path: string; body: Body }> = [];
	const all: Record<string, Handler> = {
		GetSellerOrder: (body) => connectOk({ order: order(String(body.orderNo)) }),
		ListSellerOrders: () =>
			connectOk({
				orders: [
					{
						orderNo: "O7K1",
						status: "ORDER_STATUS_PAID",
						buyer: { buyerId: "88", displayName: "買家甲" },
						recipient: hidden,
						lines: [line],
						payableAmount: money(660),
						placedAt: AT,
					},
				],
			}),
		GetSellerOrderStatusCounts: () => connectOk({ pendingShipment: "1" }),
		RevealRecipientContact: () =>
			connectOk({ recipient: full, buyerNote: "請放管理室" }),
		...handlers,
	};
	server.use(
		http.all(/\/hawkr\.\w+\.v1alpha1\.\w+Service\//, async ({ request }) => {
			const url = new URL(request.url);
			const method = url.pathname.split("/").at(-1) ?? "";
			const body = JSON.parse(
				request.method === "GET"
					? (url.searchParams.get("message") ?? "{}")
					: await request.text(),
			);
			calls.push({ method, path: url.pathname, body });
			return all[method]?.(body) ?? connectError(Code.Unimplemented);
		}),
	);
	return calls;
}

function scopeOf(
	capabilities: readonly DelegationCapability[],
	sessionId = SESSION_ID,
) {
	return createDelegatedScope({
		storeId: "9001",
		sessionId,
		identity: {
			sessionId,
			adminId: "1",
			storeId: "9001",
			issuedAt: AT,
			revision: 0,
		},
		summary: {
			sessionId,
			displayCode: "OPS-1",
			target: { storeId: "9001", sellerAccountId: "1", storeName: "代行店" },
			actor: { adminId: "1", displayName: "admin" },
			reason: { code: "SUPPORT" },
			caseReference: null,
			capabilities: [...capabilities],
			issuedAt: AT,
			expiresAt: AT,
			status: "active",
			revision: 0,
		},
		capabilities,
		actingNotice: "以店家名義執行，並記錄你的身分。",
	});
}

function mount(
	element: React.ReactElement,
	capabilities: readonly DelegationCapability[] = READ_AND_FULFILL,
) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	const tree = (child: React.ReactElement, sessionId?: string) =>
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(NuqsTestingAdapter, {
					searchParams: "",
					hasMemory: true,
					children: withAppRouter(
						React.createElement(SellerDataScopeProvider, {
							scope: scopeOf(capabilities, sessionId),
							children: child,
						}),
					),
				}),
			),
		);
	const view = render(tree(element));
	return {
		client,
		show: (child: React.ReactElement, sessionId?: string) =>
			view.rerender(tree(child, sessionId)),
	};
}

const detail = (orderNo = "O7K1") =>
	React.createElement(OrderDetailClient, { orderNo, bare: false });

const revealButton = () =>
	screen.queryByRole("button", { name: "顯示收件資料" });
const telLink = () => screen.queryByRole("link", { name: /電話聯絡/ });
const methods = (calls: Array<{ method: string }>) =>
	calls.map((call) => call.method);

describe("delegated order list", () => {
	it("offers no export, no buyer message and no customer link", async () => {
		serve();
		mount(React.createElement(SellerOrdersPage));
		const table = within(await screen.findByRole("table"));
		await table.findByText("O7K1");
		expect(screen.queryByRole("button", { name: /匯出/ })).toBeNull();
		expect(screen.getByPlaceholderText("搜尋訂單編號或商品")).toBeTruthy();
		expect(table.queryByRole("link", { name: "買家甲" })).toBeNull();
		expect(table.getByText("買家甲")).toBeTruthy();
		fireEvent.click(table.getByRole("button", { name: "更多操作" }));
		expect(screen.getByRole("menuitem", { name: /查看/ })).toBeTruthy();
		expect(screen.queryByRole("menuitem", { name: "聯絡買家" })).toBeNull();
	});

	it.each<{ capabilities: DelegationCapability[]; shown: boolean }>([
		{ capabilities: READ_AND_FULFILL, shown: true },
		{ capabilities: [Capability.ORDERS_READ], shown: false },
	])("ship button follows orders.fulfill: $shown", async (c) => {
		const calls = serve();
		mount(React.createElement(SellerOrdersPage), c.capabilities);
		const table = within(await screen.findByRole("table"));
		await table.findByText("O7K1");
		expect(table.queryByRole("button", { name: "出貨" }) !== null).toBe(
			c.shown,
		);
		expect(methods(calls)).not.toContain("GetMyStore");
		expect(calls.every((call) => call.path.startsWith("/adm/api/"))).toBe(true);
	});
});

describe("delegated order detail", () => {
	it("keeps the recipient masked and reads no owner-only data", async () => {
		const calls = serve();
		mount(detail());
		await screen.findByText("王遮罩");
		expect(revealButton()).toBeTruthy();
		expect(telLink()).toBeNull();
		expect(screen.queryByRole("button", { name: "複製" })).toBeNull();
		expect(screen.queryByRole("button", { name: "傳送訊息" })).toBeNull();
		expect(screen.queryByRole("link", { name: "芭樂" })).toBeNull();
		expect(
			screen.getByRole("link", { name: /返回/ }).getAttribute("href"),
		).toBe(`/adm/${SESSION_ID}/orders`);
		expect(screen.queryByText("預計撥款")).toBeNull();
		expect(methods(calls)).toEqual(["GetSellerOrder"]);
	});

	it("shows no cancel, earnings or unmasked data for owner-only names in a session", async () => {
		const calls = serve();
		mount(detail(), [
			...READ_AND_FULFILL,
			...([
				"orders.cancel",
				"orders.earnings",
				"orders.export",
				"orders.message_buyer",
				"orders.view_recipient",
			] as unknown as DelegationCapability[]),
		]);
		await screen.findByText("王遮罩");
		expect(screen.queryByRole("button", { name: "取消訂單" })).toBeNull();
		expect(screen.queryByRole("button", { name: "傳送訊息" })).toBeNull();
		expect(revealButton()).toBeTruthy();
		expect(methods(calls)).not.toContain("GetMyOrderEarnings");
		expect(methods(calls)).not.toContain("GetMyStore");
	});

	it("reads no earnings in a session that can read the storefront", async () => {
		const calls = serve({
			GetMyStore: () => connectOk({ store: { storeId: "9001" } }),
		});
		const { client } = mount(detail(), [
			...READ_AND_FULFILL,
			Capability.STOREFRONT_READ,
		]);
		await screen.findByText("王遮罩");
		await waitFor(() => expect(client.isFetching()).toBe(0));
		expect(methods(calls)).toEqual(["GetSellerOrder"]);
	});

	it("shows after-sales read-only, with no handling buttons, in a session", async () => {
		const calls = serve({
			GetSellerOrder: () =>
				connectOk({
					order: order("O7K1", {
						status: "ORDER_STATUS_SHIPPED",
						afterSales: [
							{
								id: "1",
								orderNo: "O7K1",
								type: "AFTER_SALE_TYPE_RETURN",
								returnRequest: {
									status: "RETURN_REQUEST_STATUS_REQUESTED",
									reason: "RETURN_REASON_CHANGE_OF_MIND",
									respondDueAt: "2099-01-01T00:00:00Z",
								},
							},
						],
					}),
				}),
		});
		mount(detail(), [...READ_AND_FULFILL, Capability.ORDERS_REFUND]);
		await screen.findByText(/申請原因|退貨原因|不想要了/);
		for (const name of [
			"同意退貨",
			"拒絕",
			"免寄回直接退款",
			"確認收到",
			"退款給買家",
		]) {
			expect(screen.queryByRole("button", { name })).toBeNull();
		}
		expect(methods(calls)).not.toContain("GetMyStore");
	});

	it.each<{ capabilities: DelegationCapability[]; shown: boolean }>([
		{
			capabilities: [Capability.ORDERS_READ, Capability.ORDERS_REFUND],
			shown: true,
		},
		{ capabilities: READ_AND_FULFILL, shown: false },
	])("cancel entry follows orders.refund: $shown", async (c) => {
		serve();
		mount(detail(), c.capabilities);
		await screen.findByText("王遮罩");
		expect(screen.queryByRole("button", { name: "取消訂單" }) !== null).toBe(
			c.shown,
		);
	});

	it("confirms a delegated cancellation with the refund amount and repeats the request id after an unknown result", async () => {
		const calls = serve({
			CancelSellerOrder: () => connectError(Code.Unavailable),
		});
		mount(detail(), [Capability.ORDERS_READ, Capability.ORDERS_REFUND]);
		fireEvent.click(await screen.findByRole("button", { name: "取消訂單" }));
		const dialog = within(await screen.findByRole("dialog"));
		expect(dialog.getByText("退款金額：NT$ 660")).toBeTruthy();
		expect(dialog.getByText("以店家名義執行，並記錄你的身分。")).toBeTruthy();
		const reason = dialog.getByLabelText("取消原因（買家看得到）");
		fireEvent.change(reason, { target: { value: "缺貨" } });
		const sent = () => calls.filter((c) => c.method === "CancelSellerOrder");
		const submit = async () => {
			const before = sent().length;
			const button = () =>
				dialog.getByRole("button", { name: "取消訂單" }) as HTMLButtonElement;
			await waitFor(() => expect(button().disabled).toBe(false));
			fireEvent.click(button());
			await waitFor(() => expect(sent().length).toBeGreaterThan(before));
			await waitFor(() => expect(button().disabled).toBe(false), {
				timeout: 5000,
			});
		};
		await submit();
		await submit();
		const ids = new Set(sent().map((c) => c.body.requestId));
		expect(ids.size).toBe(1);
		expect(sent()[0].path).toContain("/adm/api/connect/");
		fireEvent.change(reason, { target: { value: "店家要求" } });
		await submit();
		expect(sent().at(-1)?.body.requestId).not.toBe([...ids][0]);
	});

	const shipped = () => order("O7K1", { status: "ORDER_STATUS_SHIPPED" });
	const DELEGATED_LINE = "以店家名義執行，並記錄你的身分。";
	const openRefundDialog = async () => {
		fireEvent.click(await screen.findByRole("button", { name: "退款給買家" }));
		const dialog = within(await screen.findByRole("dialog"));
		fireEvent.change(dialog.getByLabelText("退款原因（買家看得到）"), {
			target: { value: "店家來電要求退款" },
		});
		return dialog;
	};
	const confirm = (dialog: ReturnType<typeof within>) =>
		dialog.getByRole("button", { name: "確認退款" }) as HTMLButtonElement;

	it.each<{ capabilities: DelegationCapability[]; shown: boolean }>([
		{
			capabilities: [Capability.ORDERS_READ, Capability.ORDERS_REFUND],
			shown: true,
		},
		{ capabilities: READ_AND_FULFILL, shown: false },
	])("refund entry follows orders.refund: $shown", async (c) => {
		const calls = serve({
			GetSellerOrder: () => connectOk({ order: shipped() }),
		});
		mount(detail(), c.capabilities);
		await screen.findByText("王遮罩");
		expect(screen.queryByRole("button", { name: "退款給買家" }) !== null).toBe(
			c.shown,
		);
		expect(methods(calls)).not.toContain("GetMyStore");
	});

	it("shows a delegate the refund amount and the actor line, and repeats the request id after an unknown result", async () => {
		const calls = serve({
			GetSellerOrder: () => connectOk({ order: shipped() }),
			RefundSellerOrder: () => connectError(Code.Unavailable),
		});
		mount(detail(), [Capability.ORDERS_READ, Capability.ORDERS_REFUND]);
		const dialog = await openRefundDialog();
		expect(dialog.getByText(DELEGATED_LINE)).toBeTruthy();
		expect(dialog.getByDisplayValue("660")).toBeTruthy();
		const sent = () => calls.filter((c) => c.method === "RefundSellerOrder");
		const submit = async () => {
			const before = sent().length;
			await waitFor(() => expect(confirm(dialog).disabled).toBe(false), {
				timeout: 10000,
			});
			fireEvent.click(confirm(dialog));
			await waitFor(() => expect(sent().length).toBeGreaterThan(before), {
				timeout: 10000,
			});
			await waitFor(() => expect(confirm(dialog).disabled).toBe(false), {
				timeout: 10000,
			});
		};
		await submit();
		await submit();
		expect(new Set(sent().map((c) => c.body.requestId)).size).toBe(1);
		expect(sent()[0].path).toContain("/adm/api/connect/");
		expect(sent()[0].body).toMatchObject({
			orderNo: "O7K1",
			amount: money(660),
			reason: "店家來電要求退款",
		});
	}, 60000);

	it.each([
		{
			refusal: "an open after-sale case",
			shown: "這筆訂單已有處理中的申請。",
			details: [
				{
					desc: ErrorInfoSchema,
					value: {
						reason: ErrorReason[ErrorReason.AFTER_SALE_ALREADY_OPEN],
						domain: "hawkr",
					},
				},
			],
			code: Code.FailedPrecondition,
		},
		{
			refusal: "an amount over the limit",
			shown: "超過可退款金額",
			details: [
				{
					desc: BadRequestSchema,
					value: {
						fieldViolations: [
							{
								field: "amount",
								description: "exceeded",
								localizedMessage: {
									locale: "zh-TW",
									message: "超過可退款金額",
								},
							},
						],
					},
				},
			],
			code: Code.InvalidArgument,
		},
	])("tells a delegate why a refund is refused: $refusal", async (c) => {
		serve({
			GetSellerOrder: () => connectOk({ order: shipped() }),
			RefundSellerOrder: () => connectError(c.code, "refused", c.details),
		});
		mount(detail(), [Capability.ORDERS_READ, Capability.ORDERS_REFUND]);
		const dialog = await openRefundDialog();
		fireEvent.click(confirm(dialog));
		expect(await dialog.findByText(c.shown)).toBeTruthy();
	});

	it.each<{ capabilities: DelegationCapability[]; shown: boolean }>([
		{ capabilities: READ_AND_FULFILL, shown: true },
		{ capabilities: [Capability.ORDERS_READ], shown: false },
	])("ship entry follows orders.fulfill: $shown", async (c) => {
		serve();
		mount(detail(), c.capabilities);
		await screen.findByText("王遮罩");
		expect(
			screen.queryByRole("button", { name: "填寫出貨資訊" }) !== null,
		).toBe(c.shown);
	});

	it("reveals into the page only, with copy and call on the full values", async () => {
		const calls = serve();
		const { client } = mount(detail());
		await screen.findByText("王遮罩");
		fireEvent.click(revealButton() as HTMLElement);
		expect(await screen.findByText("王小明")).toBeTruthy();
		expect(screen.getByText("請放管理室")).toBeTruthy();
		expect(screen.queryByText("王遮罩")).toBeNull();
		expect(telLink()?.getAttribute("href")).toBe("tel:0912000000");
		expect(screen.getAllByRole("button", { name: "複製" })).toHaveLength(2);
		expect(revealButton()).toBeNull();
		expect(
			calls.filter((c) => c.method === "RevealRecipientContact"),
		).toHaveLength(1);
		const cached = JSON.stringify(
			[
				...client
					.getQueryCache()
					.getAll()
					.map((q) => q.state.data),
				...client
					.getMutationCache()
					.getAll()
					.map((m) => m.state.data),
			],
			(_, value) => (typeof value === "bigint" ? String(value) : value),
		);
		expect(cached).not.toContain("0912000000");
		expect(cached).not.toContain("請放管理室");
		expect(window.location.href).not.toContain("0912000000");
		expect(
			JSON.stringify([window.localStorage, window.sessionStorage]),
		).not.toContain("0912000000");
	});

	it("shows the server error and stays masked when the reveal fails", async () => {
		serve({
			RevealRecipientContact: () => connectError(Code.PermissionDenied),
		});
		mount(detail());
		await screen.findByText("王遮罩");
		fireEvent.click(revealButton() as HTMLElement);
		expect(await screen.findByRole("alert")).toBeTruthy();
		expect(screen.getByText("王遮罩")).toBeTruthy();
		expect(revealButton()).toBeTruthy();
		expect(telLink()).toBeNull();
		expect(screen.queryByRole("button", { name: "複製" })).toBeNull();
	});

	it.each([
		{ name: "order", orderNo: "O9Z9", sessionId: SESSION_ID },
		{
			name: "session",
			orderNo: "O7K1",
			sessionId: "0196a2b0-0000-7000-8000-000000000002",
		},
	])("forgets the revealed data when the $name changes", async (c) => {
		serve();
		const view = mount(detail());
		await screen.findByText("王遮罩");
		fireEvent.click(revealButton() as HTMLElement);
		await screen.findByText("王小明");
		view.show(detail(c.orderNo), c.sessionId);
		expect(screen.queryByText("王小明")).toBeNull();
		view.show(detail());
		await screen.findByText("王遮罩");
		expect(screen.queryByText("王小明")).toBeNull();
		expect(screen.queryByText("請放管理室")).toBeNull();
		expect(revealButton()).toBeTruthy();
	});

	it("drops a reveal that answers after the order changed", async () => {
		let answer: () => void = () => {};
		const gate = new Promise<void>((resolve) => {
			answer = resolve;
		});
		let answered = false;
		serve({
			RevealRecipientContact: async () => {
				await gate;
				answered = true;
				return connectOk({ recipient: full, buyerNote: "請放管理室" });
			},
		});
		const view = mount(detail());
		await screen.findByText("王遮罩");
		fireEvent.click(revealButton() as HTMLElement);
		view.show(detail("O9Z9"));
		await screen.findByText(/O9Z9/);
		answer();
		await waitFor(() => expect(answered).toBe(true));
		await new Promise((resolve) => setTimeout(resolve, 50));
		expect(screen.queryByText("王小明")).toBeNull();
	});

	it("ships through the delegated path and repeats the request id after an unknown result", async () => {
		const calls = serve({ ShipOrder: () => connectError(Code.Unavailable) });
		mount(detail());
		fireEvent.click(
			await screen.findByRole("button", { name: "填寫出貨資訊" }),
		);
		const dialog = within(await screen.findByRole("dialog"));
		fireEvent.change(dialog.getByLabelText("追蹤號碼"), {
			target: { value: "TN123" },
		});
		const sent = () => calls.filter((c) => c.method === "ShipOrder");
		const submit = async () => {
			const before = sent().length;
			const button = () =>
				dialog.getByRole("button", { name: "確認出貨" }) as HTMLButtonElement;
			await waitFor(() => expect(button().disabled).toBe(false));
			fireEvent.click(button());
			await waitFor(() => expect(sent().length).toBeGreaterThan(before));
			await waitFor(() => expect(button().disabled).toBe(false), {
				timeout: 5000,
			});
		};
		await submit();
		await submit();
		const ids = new Set(sent().map((c) => c.body.requestId));
		expect(ids.size).toBe(1);
		expect(sent()[0].path).toContain("/adm/api/connect/");
		fireEvent.change(dialog.getByLabelText("追蹤號碼"), {
			target: { value: "TN456" },
		});
		await submit();
		expect(sent().at(-1)?.body.requestId).not.toBe([...ids][0]);
	});
});

describe("delegated reveal on an order whose personal data was cleared", () => {
	const REMOVED = "收件資料已超過保存期限，已清除。";
	const SERVER_TEXT = "伺服器：收件資料已清除";
	const cleared = () =>
		connectError(Code.FailedPrecondition, "raw", [
			{
				desc: ErrorInfoSchema,
				value: {
					domain: "hawkr",
					reason: ErrorReason[ErrorReason.ORDER_PERSONAL_DATA_CLEARED],
				},
			},
			{
				desc: LocalizedMessageSchema,
				value: { locale: "zh-TW", message: SERVER_TEXT },
			},
		]);
	const clearedOrder = () =>
		connectOk({
			order: order("O7K1", {
				status: "ORDER_STATUS_COMPLETED",
				recipient: { address: { regionCode: "TW", locality: "63000030" } },
				personalDataClearedAt: AT,
			}),
		});

	it("has no reveal button once the order is cleared", async () => {
		serve({ GetSellerOrder: clearedOrder });
		mount(
			React.createElement(OrderDetailClient, { orderNo: "O7K1", bare: true }),
		);
		expect(await screen.findByText(REMOVED)).toBeTruthy();
		expect(revealButton()).toBeNull();
	});

	it.each([
		{ reload: "succeeds", ok: true },
		{ reload: "fails", ok: false },
	])(
		"reloads after the server says it was cleared and the reload $reload",
		async (c) => {
			let reads = 0;
			serve({
				GetSellerOrder: () => {
					reads += 1;
					if (reads === 1) return connectOk({ order: order("O7K1") });
					return c.ok ? clearedOrder() : connectError(Code.Internal);
				},
				RevealRecipientContact: cleared,
			});
			mount(
				React.createElement(OrderDetailClient, { orderNo: "O7K1", bare: true }),
			);
			await waitFor(() => expect(revealButton()).toBeTruthy());
			fireEvent.click(revealButton() as HTMLElement);
			await waitFor(() => expect(reads).toBe(2));
			if (c.ok) {
				expect(await screen.findByText(REMOVED)).toBeTruthy();
				expect(revealButton()).toBeNull();
			} else {
				expect(await screen.findByText(SERVER_TEXT)).toBeTruthy();
			}
		},
	);
});
