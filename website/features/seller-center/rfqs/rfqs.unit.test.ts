// @vitest-environment jsdom

import { Code } from "@connectrpc/connect";
import {
	BadRequestSchema,
	ErrorInfoSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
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

const env = vi.hoisted(() => ({ marketing: true, toasts: [] as string[] }));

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
	useNotificationToast: () => ({
		show: (toast: { title: string }) => env.toasts.push(toast.title),
	}),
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
	env.toasts.length = 0;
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

const conflict = () =>
	connectError(Code.Aborted, "conflict", [
		{
			desc: ErrorInfoSchema,
			value: { reason: "VERSION_CONFLICT", domain: "hawkr" },
		},
	]);
const rejected = (reason: string) =>
	connectError(Code.FailedPrecondition, "rejected", [
		{ desc: ErrorInfoSchema, value: { reason, domain: "hawkr" } },
	]);
const fieldError = (field: string) =>
	connectError(Code.InvalidArgument, "invalid", [
		{
			desc: BadRequestSchema,
			value: { fieldViolations: [{ field, description: "bad" }] },
		},
	]);

function submittedQuote(body: Body, over: Record<string, unknown> = {}) {
	const { validDays, ...quote } = body.quote as Record<string, unknown>;
	const submitted = Date.UTC(2026, 0, 1);
	return {
		sellerResponseId: "r1",
		sellerResponseVersion: "1",
		status: "SELLER_RESPONSE_STATUS_ACTIVE",
		submitTime: new Date(submitted).toISOString(),
		quote: {
			...quote,
			validUntilTime: new Date(
				submitted + Number(validDays) * 86_400_000,
			).toISOString(),
			...over,
		},
	};
}

function unknownThen(resend: () => Response) {
	let attempts = 0;
	return serve({
		GetSellerPublication: () => connectOk(detail()),
		SubmitSellerResponse: () => {
			attempts += 1;
			return attempts === 1 ? connectError(Code.Unavailable) : resend();
		},
	});
}

async function sendThenResend(api: ReturnType<typeof serve>) {
	mount();
	await fill();
	sendQuote();
	fireEvent.click(await screen.findByRole("button", { name: "重新送出" }));
	await waitFor(() => expect(api.sent("SubmitSellerResponse")).toHaveLength(2));
}

const goodsInput = () => screen.getByLabelText("貨款") as HTMLInputElement;

describe("送出請求固定依據的版本", () => {
	it("重新讀取不會讓依據的版本前進", async () => {
		let publicationVersion = "2";
		let attempts = 0;
		const api = serve({
			GetSellerPublication: () =>
				connectOk(
					detail({
						publication: {
							publicationId: PUBLICATION,
							publicationVersion,
							sellerFacingPayloadHash: "h".repeat(64),
						},
					}),
				),
			SubmitSellerResponse: () => {
				attempts += 1;
				publicationVersion = "3";
				return attempts === 1
					? connectError(Code.ResourceExhausted)
					: connectOk({ sellerResponse: quoted(1) });
			},
		});
		mount();
		await fill();
		sendQuote();
		await waitFor(() =>
			expect(api.sent("GetSellerPublication")).toHaveLength(2),
		);
		sendQuote();
		await waitFor(() =>
			expect(api.sent("SubmitSellerResponse")).toHaveLength(2),
		);
		expect(api.sent("SubmitSellerResponse")[1].expectedPublicationVersion).toBe(
			"2",
		);
	});

	it.each([
		["限流", () => connectError(Code.ResourceExhausted)],
		["登入過期", () => connectError(Code.Unauthenticated)],
		["沒有權限", () => connectError(Code.PermissionDenied)],
		["店家停權", () => connectError(Code.FailedPrecondition)],
		["冪等鍵內容不同", () => fieldError("client_request_id")],
		["店家幣別不符", () => fieldError("quote.total_amount")],
	])("重送遇到%s仍保留同一個請求", async (_, answer) => {
		const api = unknownThen(answer);
		await sendThenResend(api);
		await waitFor(() =>
			expect(screen.getByRole("button", { name: "重新送出" })).toHaveProperty(
				"disabled",
				false,
			),
		);
		expect(goodsInput().disabled).toBe(true);
		fireEvent.click(screen.getByRole("button", { name: "重新送出" }));
		await waitFor(() =>
			expect(api.sent("SubmitSellerResponse")).toHaveLength(3),
		);
		const [first, , third] = api.sent("SubmitSellerResponse");
		expect(third).toEqual(first);
	});

	it.each([
		["版本衝突", conflict],
		["停止寫入", () => rejected("RFQ_REQUEST_CHANGED")],
		["欄位錯誤", () => fieldError("quote.goods_amount")],
	])("重送遇到%s就放掉請求", async (_, answer) => {
		const api = unknownThen(answer);
		await sendThenResend(api);
		await waitFor(() => expect(goodsInput().disabled).toBe(false));
		expect(screen.queryByRole("button", { name: "重新送出" })).toBeNull();
	});

	async function checkAfterUnknown(
		latest: (request: Body) => Record<string, unknown> | undefined,
	) {
		let request: Body | undefined;
		const api = serve({
			GetSellerPublication: () =>
				connectOk(detail({ latestResponse: request && latest(request) })),
			SubmitSellerResponse: (body) => {
				request ??= body;
				return connectError(Code.Unavailable);
			},
		});
		mount();
		await fill();
		sendQuote();
		fireEvent.click(
			await screen.findByRole("button", { name: "查看目前狀態" }),
		);
		return api;
	}

	it("查看目前狀態看到內容相同的新版本才算送出", async () => {
		await checkAfterUnknown((request) => submittedQuote(request));
		await waitFor(() => expect(env.toasts).toEqual(["報價已送出"]));
	});

	it.each([
		["貨款", { goodsAmount: money(1) }],
		["有效天數", { validUntilTime: "2026-03-01T00:00:00Z" }],
		["備註", { termsNote: "別的條件" }],
	])("新版本的%s不同就當版本衝突", async (_, over) => {
		const api = await checkAfterUnknown((request) =>
			submittedQuote(request, over),
		);
		await screen.findByText(/已在其他地方更新/);
		expect(env.toasts).toEqual([]);
		expect(goodsInput().value).toBe("9000");
		expect(goodsInput().disabled).toBe(false);
		sendQuote("修訂報價");
		await waitFor(() =>
			expect(api.sent("SubmitSellerResponse")).toHaveLength(2),
		);
		expect(api.sent("SubmitSellerResponse")[1]).toMatchObject({
			expectedSellerResponseVersion: "1",
		});
	});

	it("查看目前狀態沒有新版本就解鎖，依據版本不動", async () => {
		const api = await checkAfterUnknown(() => undefined);
		await waitFor(() => expect(goodsInput().disabled).toBe(false));
		expect(env.toasts).toEqual([]);
		sendQuote();
		await waitFor(() =>
			expect(api.sent("SubmitSellerResponse")).toHaveLength(2),
		);
		const [first, second] = api.sent("SubmitSellerResponse");
		expect(second.expectedSellerResponseVersion).toBe(
			first.expectedSellerResponseVersion,
		);
		expect(second.clientRequestId).not.toBe(first.clientRequestId);
	});
});

describe("預計到貨日", () => {
	const dateInput = () => screen.getByLabelText("預計到貨日（選填）");

	function typeDate(value: string) {
		fireEvent.focus(dateInput());
		fireEvent.change(dateInput(), { target: { value } });
		fireEvent.blur(dateInput());
	}

	it.each(["2099/13/40", "2000/01/01"])(
		"輸入 %s 時不送出並顯示日期錯誤",
		async (value) => {
			serve({ GetSellerPublication: () => connectOk(detail()) });
			mount();
			await fill();
			typeDate("2099/01/02");
			typeDate(value);
			fireEvent.click(screen.getByRole("button", { name: "送出報價" }));
			expect(screen.queryByRole("button", { name: "確認送出" })).toBeNull();
			expect(dateInput().getAttribute("aria-invalid")).toBe("true");
			typeDate("2099/01/03");
			fireEvent.click(screen.getByRole("button", { name: "送出報價" }));
			expect(screen.getByRole("button", { name: "確認送出" })).toBeTruthy();
		},
	);

	it("確認框列出預計到貨日，未填就沒有這列", async () => {
		serve({ GetSellerPublication: () => connectOk(detail()) });
		mount();
		await fill();
		fireEvent.click(screen.getByRole("button", { name: "送出報價" }));
		expect(screen.queryByText("預計到貨日")).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "返回修改" }));
		typeDate("2099/01/02");
		fireEvent.click(screen.getByRole("button", { name: "送出報價" }));
		expect(screen.getByText("預計到貨日")).toBeTruthy();
		expect(screen.getByRole("dialog").textContent).toContain("2099");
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
