// @vitest-environment jsdom

import { Code } from "@connectrpc/connect";
import { ErrorInfoSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	SellerResponseStatus,
	WriteClosedReason,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import { http } from "msw";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const env = vi.hoisted(() => ({ marketing: true }));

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
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({
		data: {
			capabilities: [
				{ capability: SellerCapability.MARKETING, active: env.marketing },
			],
		},
	}),
}));
vi.mock("@/lib/seller-data/useStoreCurrency", () => ({
	useStoreCurrency: () => ({ data: "TWD", isError: false }),
}));
vi.mock("@/lib/notifications/toast-context", () => ({
	useNotificationToast: () => ({ show: vi.fn() }),
}));

import { connectError, connectOk } from "@/tests/mocks/connect-response";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { server } from "@/tests/mocks/server";
import { outsideBudget, rfqActions, rfqStatus } from "./rfqModel";
import SellerRfqDetailPage from "./SellerRfqDetailPage";

beforeEach(() => {
	vi.stubGlobal("matchMedia", () => ({
		matches: false,
		addEventListener: () => {},
		removeEventListener: () => {},
	}));
});

afterEach(() => {
	vi.unstubAllGlobals();
	cleanup();
	env.marketing = true;
});

const PUBLICATION = "0190a000-0000-7000-8000-000000000004";
const money = (units: number) => ({
	currencyCode: "TWD",
	units: String(units),
});

function quoted(version: number, status = "SELLER_RESPONSE_STATUS_ACTIVE") {
	return {
		sellerResponseId: "r1",
		sellerResponseVersion: String(version),
		status,
		quote: {
			responseType: "SELLER_RESPONSE_TYPE_MANUAL_QUOTE",
			offeredQuantity: 40,
			goodsAmount: money(8000),
			shippingAmount: money(100),
			totalAmount: money(8100),
			handlingDays: 3,
			validUntilTime: "2099-01-01T00:00:00Z",
		},
	};
}

function detail(over: Record<string, unknown> = {}) {
	return {
		publication: {
			publicationId: PUBLICATION,
			publicationVersion: "2",
			sellerFacingPayloadHash: "h".repeat(64),
		},
		sellerFacingPayload: {
			item: "帆布袋",
			quantity: 50,
			unit: "UNIT_PIECE",
		},
		...over,
	};
}

type Body = Record<string, unknown>;

function serve(handlers: Record<string, (body: Body) => Response>) {
	const calls: Array<{ method: string; body: Body }> = [];
	server.use(
		http.all(
			/\/hawkr\.procurement\.v1alpha1\.SellerProcurementAppService\//,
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
	const sent = (method: string) =>
		calls.filter((call) => call.method === method).map((call) => call.body);
	return { calls, sent };
}

function mount() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(SellerRfqDetailPage, {
					publicationId: PUBLICATION,
				}),
			),
		),
	);
}

function type(label: string, value: string) {
	fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

async function fill() {
	await screen.findByLabelText("貨款");
	type("供貨數量", "45");
	type("貨款", "9000");
	type("運費", "200");
	type("付款後幾個工作日內出貨", "5");
}

function sendQuote(button = "送出報價") {
	fireEvent.click(screen.getByRole("button", { name: button }));
	fireEvent.click(screen.getByRole("button", { name: "確認送出" }));
}

describe("賣家送出報價", () => {
	it("送出輸入的數量與貨款加運費的總額", async () => {
		const api = serve({
			GetSellerPublication: () => connectOk(detail()),
			SubmitSellerResponse: () => connectOk({ sellerResponse: quoted(1) }),
		});
		mount();
		await fill();
		expect(screen.getByTestId("quote-total").textContent).toBe("NT$ 9,200");
		sendQuote();
		await waitFor(() =>
			expect(api.sent("SubmitSellerResponse")).toHaveLength(1),
		);
		const request = api.sent("SubmitSellerResponse")[0];
		expect(request).toMatchObject({
			publicationId: PUBLICATION,
			expectedPublicationVersion: "2",
			expectedSellerFacingPayloadHash: "h".repeat(64),
			quote: {
				offeredQuantity: 45,
				goodsAmount: money(9000),
				shippingAmount: money(200),
				totalAmount: money(9200),
				handlingDays: 5,
				validDays: 14,
			},
		});
		expect(request.expectedSellerResponseVersion ?? "").toBe("");
	});

	it("結果不明時重新送出同一個請求", async () => {
		let attempts = 0;
		const api = serve({
			GetSellerPublication: () => connectOk(detail()),
			SubmitSellerResponse: () => {
				attempts += 1;
				return attempts === 1
					? connectError(Code.Internal)
					: connectOk({ sellerResponse: quoted(1) });
			},
		});
		mount();
		await fill();
		sendQuote();
		fireEvent.click(await screen.findByRole("button", { name: "重新送出" }));
		await waitFor(() =>
			expect(api.sent("SubmitSellerResponse")).toHaveLength(2),
		);
		const [first, second] = api.sent("SubmitSellerResponse");
		expect(first.clientRequestId).toBeTruthy();
		expect(second).toEqual(first);
	});

	it("版本衝突保留輸入，由賣家再按一次", async () => {
		let version = 1;
		const api = serve({
			GetSellerPublication: () =>
				connectOk(detail({ latestResponse: quoted(version) })),
			SubmitSellerResponse: () => {
				if (version === 2) return connectOk({ sellerResponse: quoted(3) });
				version = 2;
				return connectError(Code.Aborted, "conflict", [
					{
						desc: ErrorInfoSchema,
						value: { reason: "VERSION_CONFLICT", domain: "hawkr" },
					},
				]);
			},
		});
		mount();
		fireEvent.click(await screen.findByRole("button", { name: "修訂報價" }));
		type("貨款", "9500");
		sendQuote("修訂報價");
		await screen.findByText(/已在其他地方更新/);
		expect(api.sent("SubmitSellerResponse")).toHaveLength(1);
		expect(api.sent("SubmitSellerResponse")[0]).toMatchObject({
			expectedSellerResponseVersion: "1",
		});
		expect((screen.getByLabelText("貨款") as HTMLInputElement).value).toBe(
			"9500",
		);
		sendQuote("修訂報價");
		await waitFor(() =>
			expect(api.sent("SubmitSellerResponse")).toHaveLength(2),
		);
		const [first, second] = api.sent("SubmitSellerResponse");
		expect(second.expectedSellerResponseVersion).toBe("2");
		expect(second.clientRequestId).not.toBe(first.clientRequestId);
	});

	it("停權的店不打詢價 API", async () => {
		env.marketing = false;
		const api = serve({ GetSellerPublication: () => connectOk(detail()) });
		mount();
		await new Promise((resolve) => setTimeout(resolve, 20));
		expect(api.calls).toHaveLength(0);
	});

	it("成交的詢價顯示已成交並連到訂單", async () => {
		serve({
			GetSellerPublication: () =>
				connectOk(
					detail({
						latestResponse: quoted(1),
						writeClosedReason: "WRITE_CLOSED_REASON_DEADLINE_PASSED",
						acceptance: { orderNo: "O7K1", sellerResponseVersion: "1" },
					}),
				),
		});
		mount();
		expect((await screen.findByTestId("rfq-status")).textContent).toBe(
			"已成交",
		);
		expect(
			screen.getByRole("link", { name: "查看訂單" }).getAttribute("href"),
		).toBe("/seller-center/orders?focus=O7K1");
		expect(screen.queryByRole("button", { name: "撤回報價" })).toBeNull();
	});
});

describe("狀態與按鈕", () => {
	const state = (
		writeClosedReason: WriteClosedReason,
		latestStatus?: SellerResponseStatus,
	) => ({ acceptance: undefined, writeClosedReason, latestStatus });
	const { ACTIVE, WITHDRAWN, EXPIRED } = SellerResponseStatus;
	const R = WriteClosedReason;

	it.each([
		[R.UNSPECIFIED, undefined, "send", false, true],
		[R.UNSPECIFIED, ACTIVE, "revise", true, true],
		[R.UNSPECIFIED, WITHDRAWN, "requote", false, true],
		[R.UNSPECIFIED, EXPIRED, "requote", false, true],
		[R.ACTIVE_ACCEPTANCE, ACTIVE, null, false, false],
		[R.DEADLINE_PASSED, undefined, null, false, false],
		[R.DEADLINE_PASSED, ACTIVE, null, true, false],
		[R.REQUEST_CHANGED, ACTIVE, null, true, true],
		[R.REQUEST_CHANGED, undefined, null, false, true],
		[R.REQUEST_CLOSED, ACTIVE, null, false, false],
		[R.REQUESTER_DELETED, ACTIVE, null, false, false],
		[R.DECLINED, ACTIVE, null, false, false],
	] as const)("%s %s", (reason, status, quote, withdraw, decline) => {
		expect(rfqActions(state(reason, status))).toEqual({
			quote,
			withdraw,
			decline,
		});
	});

	it("標籤依序取第一個成立的", () => {
		expect(rfqStatus(state(R.DEADLINE_PASSED, ACTIVE))).toEqual({
			kind: "response",
			status: ACTIVE,
		});
		expect(rfqStatus(state(R.DEADLINE_PASSED, WITHDRAWN))).toEqual({
			kind: "response",
			status: WITHDRAWN,
		});
		expect(rfqStatus(state(R.DEADLINE_PASSED))).toEqual({
			kind: "closed",
			reason: R.DEADLINE_PASSED,
		});
		expect(rfqStatus(state(R.REQUEST_CLOSED, WITHDRAWN))).toEqual({
			kind: "closed",
			reason: R.REQUEST_CLOSED,
		});
		expect(rfqStatus(state(R.REQUEST_CHANGED, ACTIVE))).toEqual({
			kind: "closed",
			reason: R.REQUEST_CHANGED,
		});
		expect(rfqStatus(state(R.UNSPECIFIED))).toEqual({ kind: "pending" });
	});

	it("超出預算用和伺服器相同的整數比較", () => {
		const n = BigInt;
		expect(outsideBudget(n(400), 2, n(200), n(200))).toBe(false);
		expect(outsideBudget(n(401), 2, n(200), n(200))).toBe(true);
		expect(outsideBudget(n(399), 2, n(200), n(200))).toBe(true);
	});
});
