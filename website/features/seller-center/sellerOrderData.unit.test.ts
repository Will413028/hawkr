// @vitest-environment jsdom

import { Code } from "@connectrpc/connect";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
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
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7", activeRole: "seller" }),
}));
vi.mock("@/lib/auth/zone-identity", () => ({
	useZoneIdentity: () => ({ nickname: "賣家" }),
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({ data: null }),
	useMyOnboarding: () => ({ onboarding: null, loading: false }),
}));
vi.mock("@/lib/hooks/useSellerDashboard", () => ({
	useSellerDashboard: () => ({
		data: null,
		loadFailed: false,
		refresh: async () => {},
	}),
}));
vi.mock("@/lib/hooks/useSellerProducts", () => ({
	useMyProductCount: () => ({ data: 0 }),
}));
vi.mock("@/lib/seller/cert-gate", () => ({
	CERT_PAGE_HREF: "/cert",
	useCertGate: () => ({
		loading: false,
		approved: false,
		paymentAccountCompleted: true,
		paymentAccount: null,
		platformReviewCompleted: true,
		application: null,
		onboarding: null,
	}),
}));
vi.mock("@/lib/seller/wallet-transactions", () => ({
	walletShowsTransactions: () => true,
}));
vi.mock("./dashboard/OnboardingProgressCard", () => ({
	default: () => null,
}));
vi.mock("@/lib/hooks/useSellerCustomers", () => ({
	useSellerCustomers: () => ({
		data: [
			{
				id: "88",
				name: "買家甲",
				tags: [],
				totalSpent: 0,
				orderCount: 1,
				avatar: "",
			},
		],
		loading: false,
		error: null,
		hasMore: false,
		loadingMore: false,
		loadMore: async () => {},
	}),
	useInvalidateSellerCustomers: () => async () => {},
}));
vi.mock("@/lib/hooks/useSellerTags", () => ({
	useSellerTags: () => ({ tags: [], error: null }),
}));
vi.mock("@/lib/hooks/useCustomerDetail", () => ({
	useCustomerDetail: () => ({
		data: { detail: null },
		loading: false,
		error: null,
	}),
	useInvalidateCustomerDetail: () => async () => {},
}));
vi.mock("./customers/CustomerTagEditor", () => ({ default: () => null }));
vi.mock("./customers/CustomerDetailDrawer", () => ({ default: () => null }));
vi.mock("@/lib/hooks/useCrmStoreId", () => ({
	useCrmStoreId: () => ({ storeId: "3", loading: false, error: null }),
}));
const chat = vi.hoisted(() => ({
	items: [
		{
			id: "c1",
			targetUserId: "88",
			targetNickname: "買家甲",
			lastMessage: "哈囉",
			lastMessageAt: 0,
			unreadCount: 0,
		},
	],
	refresh: async () => {},
}));
vi.mock("@/lib/hooks/useChat", () => ({
	useConversations: () => ({
		items: chat.items,
		loading: false,
		error: null,
		refresh: chat.refresh,
	}),
}));
vi.mock("@/lib/seller/crm", async (original) => ({
	...(await original<typeof import("@/lib/seller/crm")>()),
	listAllCustomers: async () => [],
	listTags: async () => [],
}));

import { connectError, connectOk } from "@/tests/mocks/connect-response";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { server } from "@/tests/mocks/server";
import CustomerDetailPanel from "./customers/CustomerDetailPanel";
import CustomersClient from "./customers/CustomersClient";
import DashboardPage from "./dashboard/DashboardPage";
import SellerMessagesWorkspaceClient from "./messages/SellerMessagesWorkspaceClient";
import WalletClient from "./wallet/WalletClient";

afterEach(cleanup);

const item = (orderNo: string, status = "ORDER_STATUS_PAID") => ({
	orderNo,
	status,
	buyer: { buyerId: "88", displayName: "買家甲" },
	recipient: { name: "王小明", phone: "0912000000" },
	lines: [{ id: "l1", productTitle: "芭樂", quantity: 1 }],
	payableAmount: { currencyCode: "TWD", units: "660" },
	placedAt: "2026-12-22T04:00:00Z",
});

type Body = Record<string, unknown>;

function serve(handler: (body: Body) => Response) {
	const calls: Body[] = [];
	server.use(
		http.all(
			/\/hawkr\.ordering\.v1alpha1\.OrderingAppService\/ListSellerOrders/,
			async ({ request }) => {
				const body = JSON.parse(
					request.method === "GET"
						? (new URL(request.url).searchParams.get("message") ?? "{}")
						: await request.text(),
				);
				calls.push(body);
				return handler(body);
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
				React.createElement(NuqsTestingAdapter, { children: element }),
			),
		),
	);
}

describe("dashboard pending orders", () => {
	const page = () => mount(React.createElement(DashboardPage));

	it("lists paid orders from the ordering read", async () => {
		const calls = serve(() => connectOk({ orders: [item("O1")] }));
		page();
		expect((await screen.findAllByText("O1")).length).toBeGreaterThan(0);
		expect(calls[0].statuses).toEqual(["ORDER_STATUS_PAID"]);
		expect(screen.queryByText("配送 / 類型")).toBeNull();
	});

	it("says there is nothing to do when the list is empty", async () => {
		serve(() => connectOk({}));
		page();
		expect(await screen.findByText("目前沒有待處理項目")).toBeTruthy();
	});

	it("offers retry when the pending orders read fails", async () => {
		let fail = true;
		serve(() =>
			fail ? connectError(Code.Internal) : connectOk({ orders: [item("O1")] }),
		);
		page();
		const retry = await screen.findByRole("button", { name: "重試" });
		expect(screen.queryByText("目前沒有待處理項目")).toBeNull();
		fail = false;
		fireEvent.click(retry);
		expect((await screen.findAllByText("O1")).length).toBeGreaterThan(0);
	});
});

describe("dashboard pending order whose personal data was cleared", () => {
	it("shows the removed label in place of the recipient", async () => {
		serve(() =>
			connectOk({
				orders: [
					{
						...item("O1"),
						recipient: { address: { regionCode: "TW" } },
						personalDataClearedAt: "2026-12-22T04:00:00Z",
					},
				],
			}),
		);
		mount(React.createElement(DashboardPage));
		expect((await screen.findAllByText("已清除")).length).toBeGreaterThan(0);
		expect(screen.queryByText(/王小明|0912000000/)).toBeNull();
	});
});

describe("wallet transactions", () => {
	const page = () => mount(React.createElement(WalletClient));

	it("lists completed orders", async () => {
		const calls = serve(() =>
			connectOk({ orders: [item("O1", "ORDER_STATUS_COMPLETED")] }),
		);
		page();
		expect((await screen.findAllByText(/O1/)).length).toBeGreaterThan(0);
		expect(screen.getAllByText(/NT\$ 660/).length).toBeGreaterThan(0);
		expect(calls[0].statuses).toEqual(["ORDER_STATUS_COMPLETED"]);
	});

	it("shows the empty text", async () => {
		serve(() => connectOk({}));
		page();
		expect(await screen.findByText("目前還沒有交易成功的訂單。")).toBeTruthy();
	});

	it("offers retry when the transactions read fails", async () => {
		serve(() => connectError(Code.Internal));
		page();
		expect(await screen.findByRole("button", { name: "重試" })).toBeTruthy();
		expect(screen.queryByText("目前還沒有交易成功的訂單。")).toBeNull();
	});
});

describe("customer order data", () => {
	it("the customer list reads one latest order per customer", async () => {
		const calls = serve(() => connectOk({ orders: [item("O1")] }));
		mount(React.createElement(CustomersClient));
		expect((await screen.findAllByText(/2026.12.22/)).length).toBeGreaterThan(
			0,
		);
		expect(calls).toEqual([{ buyerId: "88", pageSize: 1 }]);
	});

	it("the customer detail pages through that buyer's orders", async () => {
		const calls = serve((body) =>
			body.pageToken === "p2"
				? connectOk({ orders: [item("O2")] })
				: connectOk({ orders: [item("O1")], nextPageToken: "p2" }),
		);
		mount(React.createElement(CustomerDetailPanel, { buyerId: "88" }));
		expect(await screen.findByRole("link", { name: "O1" })).toBeTruthy();
		fireEvent.click(screen.getByRole("button", { name: "載入更多" }));
		expect(await screen.findByRole("link", { name: "O2" })).toBeTruthy();
		expect(screen.getByRole("link", { name: "O1" })).toBeTruthy();
		expect(calls.every((body) => body.buyerId === "88")).toBe(true);
	});

	it("the customer detail says when there are no purchases", async () => {
		serve(() => connectOk({}));
		mount(React.createElement(CustomerDetailPanel, { buyerId: "88" }));
		expect(await screen.findByText("尚無購買紀錄")).toBeTruthy();
	});

	it("the customer detail offers retry when the read fails", async () => {
		serve(() => connectError(Code.Internal));
		mount(React.createElement(CustomerDetailPanel, { buyerId: "88" }));
		expect(await screen.findByRole("button", { name: "重試" })).toBeTruthy();
		expect(screen.queryByText("尚無購買紀錄")).toBeNull();
	});

	it("the message workspace shows each conversation's latest order", async () => {
		const calls = serve(() => connectOk({ orders: [item("O9")] }));
		mount(React.createElement(SellerMessagesWorkspaceClient));
		await waitFor(() =>
			expect(screen.getAllByText(/O9/).length).toBeGreaterThan(0),
		);
		expect(calls).toEqual([{ buyerId: "88", pageSize: 1 }]);
	});
});
