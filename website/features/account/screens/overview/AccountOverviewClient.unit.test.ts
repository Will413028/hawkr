// @vitest-environment jsdom

import { Code } from "@connectrpc/connect";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { http } from "msw";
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
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "42", activeRole: "buyer" }),
}));

vi.mock("@/lib/auth/zone-identity", () => ({
	useZoneIdentity: () => ({ accountId: "42", nickname: "阿明" }),
}));
vi.mock("@/features/seller/payouts/PayoutsAccountEntry", () => ({
	default: () => null,
}));
vi.mock("@/features/seller/measures/MeasuresAccountEntry", () => ({
	default: () => null,
}));
vi.mock("@/lib/hooks/useAccount", () => ({
	useCoupons: () => ({ my: [] }),
	useMemberCards: () => ({ cards: [] }),
	useFollowing: () => ({ items: [] }),
	useFavorites: () => ({ items: [], loading: false, error: null }),
}));

import { connectError, connectOk } from "@/tests/mocks/connect-response";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { server } from "@/tests/mocks/server";
import AccountOverviewClient from "./AccountOverviewClient";

afterEach(cleanup);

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

type Handler = (body: Record<string, unknown>) => Response | Promise<Response>;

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

function mount() {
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
				React.createElement(AccountOverviewClient),
			),
		),
	);
}

const counts = () =>
	connectOk({
		pendingPayment: "1",
		paid: "3",
		shipped: "2",
		completed: "7",
		cancelled: "4",
	});

const href = (name: string | RegExp) =>
	screen.getByRole("link", { name }).getAttribute("href");

describe("account overview order tasks", () => {
	it("takes the three counts from GetOrderStatusCounts", async () => {
		serve({
			GetOrderStatusCounts: counts,
			ListOrders: () => connectOk({ orders: [] }),
		});
		mount();
		expect(await screen.findByRole("link", { name: "待付款1" })).toBeTruthy();
		expect(href("待付款1")).toBe("/account/orders?status=pending_payment");
		expect(href("待出貨3")).toBe("/account/orders?status=preparing");
		expect(href("已出貨2")).toBe("/account/orders?status=shipping");
	});

	it("links the reviews entry to the pending list without a number", async () => {
		serve({
			GetOrderStatusCounts: counts,
			ListOrders: () => connectOk({ orders: [] }),
		});
		mount();
		await screen.findByRole("link", { name: "待付款1" });
		expect(href("待評價")).toBe("/account/reviews");
	});

	it("shows no number instead of zero when the counts fail", async () => {
		serve({
			GetOrderStatusCounts: () => connectError(Code.Internal),
			ListOrders: () => connectOk({ orders: [] }),
		});
		mount();
		await screen.findByText("還沒有任何訂單");
		expect(screen.getByRole("link", { name: "待付款—" })).toBeTruthy();
	});
});

describe("account overview recent orders", () => {
	it("asks for three orders of any status and links to the whole list", async () => {
		const calls = serve({
			GetOrderStatusCounts: counts,
			ListOrders: () => connectOk({ orders: [listItem("A1"), listItem("B2")] }),
		});
		mount();
		expect(await screen.findByText(/· A1/)).toBeTruthy();
		expect(screen.getByText(/· B2/)).toBeTruthy();
		const list = calls.filter((c) => c.method === "ListOrders");
		expect(list).toHaveLength(1);
		expect(list[0].body.pageSize).toBe(3);
		expect(list[0].body.statuses).toBeUndefined();
		expect(href("查看全部 ›")).toBe("/account/orders");
	});

	it("shows loading before the orders arrive", () => {
		serve({
			GetOrderStatusCounts: counts,
			ListOrders: () => new Promise<Response>(() => {}),
		});
		mount();
		expect(screen.getByText("載入中…")).toBeTruthy();
		expect(screen.queryByText("還沒有任何訂單")).toBeNull();
	});

	it("says so when there is no order", async () => {
		serve({
			GetOrderStatusCounts: counts,
			ListOrders: () => connectOk({ orders: [] }),
		});
		mount();
		expect(await screen.findByText("還沒有任何訂單")).toBeTruthy();
	});

	it("shows a retry without the empty text when it fails, and recovers", async () => {
		let attempts = 0;
		serve({
			GetOrderStatusCounts: counts,
			ListOrders: () =>
				++attempts === 1
					? connectError(Code.Internal)
					: connectOk({ orders: [listItem("A1")] }),
		});
		mount();
		const retry = await screen.findByRole("button", { name: "重試" });
		expect(screen.queryByText("還沒有任何訂單")).toBeNull();
		fireEvent.click(retry);
		expect(await screen.findByText(/· A1/)).toBeTruthy();
	});
});
