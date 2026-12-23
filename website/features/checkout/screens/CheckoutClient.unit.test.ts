// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	ErrorInfoSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	CartLineSchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import {
	ConfirmCheckoutResponseSchema,
	PreviewCheckoutResponseSchema,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	PaymentSchema,
	PaymentStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	AcceptSellerQuoteResponseSchema,
	PreviewQuoteCheckoutResponseSchema,
	QuoteAcceptability,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	type CheckoutDraft,
	readCheckoutDraft,
	writeCheckoutDraft,
} from "@/lib/checkout/draft";
import { messagesFor } from "@/lib/intl/config";
import { twd } from "@/tests/helpers/money";

const mocks = vi.hoisted(() => ({
	search: new URLSearchParams(),
	push: vi.fn(),
	replace: vi.fn(),
	cart: undefined as unknown,
	addresses: [] as unknown[],
	preview: vi.fn(),
	confirm: vi.fn(),
	createPayment: vi.fn(),
	getPayment: vi.fn(),
	previewQuote: vi.fn(),
	accept: vi.fn(),
	submit: vi.fn(),
	confirmPayment: vi.fn(),
}));

vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	useSearchParams: () => mocks.search,
}));
vi.mock("@/lib/connect/ordering", () => ({
	orderingAppClient: () => ({
		previewCheckout: mocks.preview,
		confirmCheckout: mocks.confirm,
	}),
}));
vi.mock("@/lib/connect/payment", () => ({
	paymentAppClient: () => ({
		createPayment: mocks.createPayment,
		getPayment: mocks.getPayment,
	}),
}));
vi.mock("@/lib/connect/procurement", () => ({
	buyerProcurementClient: () => ({
		previewQuoteCheckout: mocks.previewQuote,
		acceptSellerQuote: mocks.accept,
	}),
}));
vi.mock("@/lib/hooks/useCart", () => ({
	EMPTY_SKU_IDS: [],
	useCart: () => mocks.cart,
}));
vi.mock("@/lib/hooks/useAddresses", () => ({
	useAddresses: () => ({ addresses: mocks.addresses, loading: false }),
}));
vi.mock("@/lib/hooks/useBuyerOrders", () => ({
	useRefreshBuyerOrders: () => vi.fn(),
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7" }),
}));
vi.mock("@/lib/auth/zone-identity", () => ({
	useZoneIdentity: () => ({ accountId: "7" }),
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push: mocks.push, replace: mocks.replace }),
}));
vi.mock("@/lib/analytics/events", () => ({
	trackBeginCheckout: vi.fn(),
	trackAddPaymentInfo: vi.fn(),
}));
vi.mock("@/features/checkout/components/PaymentSection", async () => {
	const React = await import("react");
	return {
		default: ({ onHandle }: { onHandle: (handle: unknown) => void }) => {
			React.useEffect(() => {
				onHandle({
					stripe: { confirmPayment: mocks.confirmPayment },
					elements: { submit: mocks.submit },
				});
			}, [onHandle]);
			return null;
		},
	};
});
vi.mock("@/components/shared/Link", () => ({
	default: ({ children, href }: { children?: React.ReactNode; href: string }) =>
		React.createElement("a", { href }, children),
}));
vi.mock("@/components/shared/BackLink", () => ({ BackLink: () => null }));
vi.mock("@/components/shared/AppImage", () => ({ default: () => null }));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/AddressPickerSheet", () => ({
	AddressPickerSheet: () => null,
}));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		children,
		href,
		disabled,
		onClick,
	}: {
		children?: React.ReactNode;
		href?: string;
		disabled?: boolean;
		onClick?: () => void;
	}) =>
		href
			? React.createElement("a", { href }, children)
			: React.createElement(
					"button",
					{ type: "button", disabled, onClick },
					children,
				),
}));

import CheckoutClient from "./CheckoutClient";

const RECIPIENT = {
	addressId: "a1",
	name: "王小明",
	phone: "0912345678",
	administrativeArea: "63000",
	locality: "63000030",
	addressLines: ["信義路 1 號"],
};

function cartLine(skuId: string, price: number) {
	return create(CartLineSchema, {
		skuId,
		productId: `p-${skuId}`,
		title: `商品 ${skuId}`,
		quantity: 2,
		price: twd(price),
	});
}

function installCart(lines = [cartLine("101", 300), cartLine("201", 100)]) {
	mocks.cart = {
		items: lines,
		groups: [create(CartStoreGroupSchema, { lines })],
		loading: false,
		selectionPreviewReady: true,
		error: null,
		refresh: vi.fn(async () => {}),
	};
}

const DRAFT: CheckoutDraft = {
	version: 3,
	createdAt: 1000,
	stores: [
		{
			storeId: "1",
			name: "甲店",
			skuIds: ["101"],
			shippingOptionHandle: "std",
		},
		{ storeId: "2", name: "乙店", skuIds: ["201"], shippingOptionHandle: "" },
	],
	recipient: RECIPIENT,
	voucher: { id: "v-9", title: "平台券" },
	notes: {},
};

function previewResponse(payable = [660, 310]) {
	const store = (
		id: string,
		name: string,
		skuId: string,
		price: number,
		amount: number,
	) => ({
		store: { id, name },
		items: [
			{
				skuId,
				productId: `p-${skuId}`,
				productTitle: `商品 ${skuId}`,
				quantity: 2,
				unitPrice: twd(price),
				lineTotal: twd(price * 2),
			},
		],
		selectedShippingOptionHandle: `handle-${id}`,
		shippingFee: twd(60),
		payableAmount: twd(amount),
		handlingDays: 2,
	});
	const total = payable[0] + payable[1];
	return create(PreviewCheckoutResponseSchema, {
		stores: [
			store("1", "甲店", "101", 300, payable[0]),
			store("2", "乙店", "201", 100, payable[1]),
		],
		itemsSubtotal: twd(800),
		shippingFeeTotal: twd(120),
		discountTotal: twd(0),
		payableTotal: twd(total),
		paymentPublishableKey: "pk_test",
	});
}

function confirmResponse(payable = [660, 310]) {
	return create(ConfirmCheckoutResponseSchema, {
		orders: payable.map((amount, index) => ({
			orderNo: `O${index + 1}`,
			payableAmount: twd(amount),
		})),
		payableTotal: twd(payable[0] + payable[1]),
	});
}

function reasoned(
	reason: string,
	message: string,
	code: Code,
	metadata: Record<string, string> = {},
) {
	return new ConnectError(message, code, undefined, [
		{
			desc: ErrorInfoSchema,
			value: { reason, domain: "hawkr", metadata },
		},
		{ desc: LocalizedMessageSchema, value: { locale: "zh-TW", message } },
	]);
}

function mount() {
	const client = new QueryClient();
	render(
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages: messagesFor("zh-TW"),
			children: React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(CheckoutClient),
			),
		}),
	);
}

async function pressWhenReady(name: string) {
	const button = await screen.findByRole("button", { name });
	await waitFor(() => expect(button).toHaveProperty("disabled", false));
	fireEvent.click(button);
}

const SUBMIT = "確認下單並付款";

beforeEach(() => {
	vi.resetAllMocks();
	mocks.search = new URLSearchParams();
	sessionStorage.clear();
	localStorage.clear();
	installCart();
	writeCheckoutDraft(DRAFT);
	mocks.preview.mockResolvedValue(previewResponse());
	mocks.confirm.mockResolvedValue(confirmResponse());
	mocks.submit.mockResolvedValue({});
	mocks.confirmPayment.mockResolvedValue({});
	mocks.createPayment.mockResolvedValue({
		payment: create(PaymentSchema, {
			orderNos: ["O1", "O2"],
			status: PaymentStatus.AWAITING_PAYMENT,
			session: {
				provider: {
					case: "stripe",
					value: { clientSecret: "secret", publishableKey: "pk_test" },
				},
			},
		}),
	});
	mocks.getPayment.mockResolvedValue({
		payment: create(PaymentSchema, { status: PaymentStatus.SUCCEEDED }),
	});
});

afterEach(cleanup);

describe("cart checkout", () => {
	it("previews with the cart prices, the area codes, each store choice and the voucher", async () => {
		mount();
		await screen.findByText("將建立 2 張訂單");
		expect(mocks.preview.mock.calls[0][0]).toEqual({
			items: [
				{ skuId: "101", quantity: 2, expectedUnitPrice: expectMoney(300) },
				{ skuId: "201", quantity: 2, expectedUnitPrice: expectMoney(100) },
			],
			destination: {
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000030",
				addressLines: ["信義路 1 號"],
			},
			storeSelections: [
				{ storeId: "1", shippingOptionHandle: "std" },
				{ storeId: "2", shippingOptionHandle: "" },
			],
			voucherId: "v-9",
		});
	});

	it("confirms with each store note and the previewed fee, then pays both orders together", async () => {
		mount();
		const notes = await screen.findAllByLabelText("給賣家的備註");
		fireEvent.change(notes[0], { target: { value: " 甲店備註 " } });
		fireEvent.change(notes[1], { target: { value: "乙店備註" } });
		await pressWhenReady(SUBMIT);
		await waitFor(() =>
			expect(mocks.push).toHaveBeenCalledWith("/checkout/success?order=O1"),
		);
		const request = mocks.confirm.mock.calls[0][0];
		expect(request.receiverName).toBe("王小明");
		expect(request.receiverPhone).toBe("0912345678");
		expect(request.voucherId).toBe("v-9");
		expect(request.storeSelections).toEqual([
			{
				storeId: "1",
				shippingOptionHandle: "handle-1",
				expectedShippingFee: expectMoney(60),
				buyerNote: "甲店備註",
			},
			{
				storeId: "2",
				shippingOptionHandle: "handle-2",
				expectedShippingFee: expectMoney(60),
				buyerNote: "乙店備註",
			},
		]);
		expect(mocks.createPayment).toHaveBeenCalledWith({
			orderNos: ["O1", "O2"],
		});
		expect(mocks.confirmPayment.mock.calls[0][0]).toMatchObject({
			clientSecret: "secret",
		});
		expect(readCheckoutDraft()).toBeNull();
	});

	it("leaves zero orders out of the payment", async () => {
		mocks.preview.mockResolvedValue(previewResponse([0, 310]));
		mocks.confirm.mockResolvedValue(confirmResponse([0, 310]));
		mount();
		await pressWhenReady(SUBMIT);
		await waitFor(() =>
			expect(mocks.createPayment).toHaveBeenCalledWith({ orderNos: ["O2"] }),
		);
	});

	it("places a free checkout without touching payment", async () => {
		mocks.preview.mockResolvedValue(previewResponse([0, 0]));
		mocks.confirm.mockResolvedValue(confirmResponse([0, 0]));
		mount();
		await pressWhenReady("確認下單");
		await waitFor(() =>
			expect(mocks.push).toHaveBeenCalledWith("/checkout/success?order=O1"),
		);
		expect(mocks.submit).not.toHaveBeenCalled();
		expect(mocks.createPayment).not.toHaveBeenCalled();
	});

	it("shows the price change, previews again and waits for a new confirmation with a new key", async () => {
		mocks.confirm.mockRejectedValueOnce(
			reasoned("CHECKOUT_PRICE_CHANGED", "價格已變動", Code.FailedPrecondition),
		);
		mount();
		await pressWhenReady(SUBMIT);
		await screen.findByText("價格已變動");
		await waitFor(() => expect(mocks.preview).toHaveBeenCalledTimes(2));
		expect(mocks.confirm).toHaveBeenCalledTimes(1);
		expect(mocks.preview.mock.calls[1][0].storeSelections[0]).toEqual({
			storeId: "1",
			shippingOptionHandle: "",
		});
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.confirm).toHaveBeenCalledTimes(2));
		expect(mocks.confirm.mock.calls[1][0].idempotencyKey).not.toBe(
			mocks.confirm.mock.calls[0][0].idempotencyKey,
		);
	});

	it("reuses the key while the content is the same and replaces it when it changes", async () => {
		mocks.confirm.mockRejectedValue(new ConnectError("x", Code.Unavailable));
		mount();
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.confirm).toHaveBeenCalledTimes(1));
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.confirm).toHaveBeenCalledTimes(2));
		fireEvent.change(screen.getAllByLabelText("給賣家的備註")[0], {
			target: { value: "改了" },
		});
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.confirm).toHaveBeenCalledTimes(3));
		const keys = mocks.confirm.mock.calls.map((call) => call[0].idempotencyKey);
		expect(keys[1]).toBe(keys[0]);
		expect(keys[2]).not.toBe(keys[0]);
	});

	it("locks the checkout and offers the payment page when the card is declined", async () => {
		mocks.confirmPayment.mockResolvedValue({ error: { message: "卡片被拒" } });
		mount();
		await pressWhenReady(SUBMIT);
		await screen.findByText("訂單已成立，付款未完成");
		expect(screen.getByText("卡片被拒")).toBeTruthy();
		expect(
			screen.getByText("重新付款").closest("a")?.getAttribute("href"),
		).toBe("/orders/O1");
		expect(screen.queryByRole("button", { name: SUBMIT })).toBeNull();
		expect(mocks.confirm).toHaveBeenCalledTimes(1);
	});

	it("comes back to the payment page when reloaded while the payment is confirming", async () => {
		mocks.confirmPayment.mockReturnValue(new Promise(() => {}));
		mount();
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.confirmPayment).toHaveBeenCalled());
		expect(mocks.replace).not.toHaveBeenCalled();
		cleanup();
		mount();
		await waitFor(() =>
			expect(mocks.replace).toHaveBeenCalledWith("/orders/O1"),
		);
		expect(screen.queryByText(/結帳資料已過期/)).toBeNull();
		expect(mocks.confirm).toHaveBeenCalledTimes(1);
	});

	it("starts a new checkout instead of the earlier order when there is a new draft", async () => {
		sessionStorage.setItem(
			"hawkr:checkout:placed",
			JSON.stringify({ scope: "cart", orderNo: "OLD" }),
		);
		mount();
		await screen.findByText("將建立 2 張訂單");
		expect(mocks.replace).not.toHaveBeenCalled();
	});

	it("shows a destination refusal inside the store it names", async () => {
		mocks.preview.mockRejectedValue(
			reasoned(
				"DESTINATION_NOT_SERVED",
				"乙店不寄送到這個地址",
				Code.FailedPrecondition,
				{ storeId: "2" },
			),
		);
		mount();
		const alert = await screen.findByRole("alert");
		expect(screen.getAllByRole("alert")).toHaveLength(1);
		expect(screen.getByRole("region", { name: "乙店" }).contains(alert)).toBe(
			true,
		);
		expect(screen.getByRole("region", { name: "甲店" }).contains(alert)).toBe(
			false,
		);
	});

	it("moves a confirm-time shipping refusal into its store block", async () => {
		mocks.confirm.mockRejectedValue(
			reasoned(
				"SHIPPING_FEE_NOT_CONFIGURED",
				"甲店尚未設定運費",
				Code.FailedPrecondition,
				{ storeId: "1" },
			),
		);
		mount();
		await pressWhenReady(SUBMIT);
		const alert = await screen.findByRole("alert");
		expect(screen.getAllByRole("alert")).toHaveLength(1);
		expect(screen.getByRole("region", { name: "甲店" }).contains(alert)).toBe(
			true,
		);
	});

	it("keeps a shipping refusal without a store id in the summary", async () => {
		mocks.preview.mockRejectedValue(
			reasoned(
				"DESTINATION_NOT_SERVED",
				"不寄送到這個地址",
				Code.FailedPrecondition,
			),
		);
		mount();
		await screen.findByText("不寄送到這個地址");
		expect(screen.queryByRole("region", { name: "甲店" })).toBeNull();
	});

	it("does not place an order when the payment fields are invalid", async () => {
		mocks.submit.mockResolvedValue({ error: { message: "卡號不完整" } });
		mount();
		await pressWhenReady(SUBMIT);
		await screen.findByText("卡號不完整");
		expect(mocks.confirm).not.toHaveBeenCalled();
	});
});

function expectMoney(amount: number) {
	return { currencyCode: "TWD", units: BigInt(amount), nanos: 0 };
}

const ADDRESS = (id: string, locality: string, isDefault = false) => ({
	id,
	receiverName: `收件人 ${id}`,
	receiverPhone: "0912000000",
	administrativeArea: "68000",
	locality,
	addressLines: ["中正路 1 號"],
	isDefault,
});

function quoteResponse(acceptability = QuoteAcceptability.ACCEPTABLE) {
	return create(PreviewQuoteCheckoutResponseSchema, {
		store: { id: "1", name: "甲店" },
		item: "帆布袋",
		spec: "米白 40×35cm",
		quantity: 50,
		goodsAmount: twd(9000),
		shippingAmount: twd(200),
		taxAmount: twd(460),
		totalAmount: twd(9660),
		handlingDays: 5,
		validUntilTime: timestampFromDate(new Date("2027-01-15T10:00:00Z")),
		deliveryArea: {
			regionCode: "TW",
			administrativeArea: "68000",
			locality: "68000020",
		},
		acceptability,
		paymentPublishableKey: "pk_test",
		sellerFacingPayloadHash: "hash-1",
		sellerResponseVersion: "3",
	});
}

describe("quote checkout", () => {
	beforeEach(() => {
		mocks.search = new URLSearchParams(
			"request_id=r1&seller_response_id=s1&version=3&conversation_id=c-1",
		);
		mocks.addresses = [
			ADDRESS("elsewhere", "68000010", true),
			ADDRESS("here", "68000020"),
		];
		mocks.previewQuote.mockResolvedValue(quoteResponse());
		mocks.accept.mockResolvedValue(
			create(AcceptSellerQuoteResponseSchema, {
				orderNo: "Q1",
				paymentDeadline: timestampFromDate(new Date("2027-01-01T00:00:00Z")),
			}),
		);
		mocks.createPayment.mockResolvedValue({
			payment: create(PaymentSchema, { status: PaymentStatus.SUCCEEDED }),
		});
	});

	it("accepts the previewed version with an address inside the quoted district only", async () => {
		mount();
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.accept).toHaveBeenCalledTimes(1));
		const request = mocks.accept.mock.calls[0][0];
		expect(request).toMatchObject({
			requestId: "r1",
			sellerResponseId: "s1",
			expectedSellerResponseVersion: "3",
			expectedSellerFacingHash: "hash-1",
			receiverName: "收件人 here",
			destination: { locality: "68000020" },
		});
		expect(screen.queryByText("收件人 elsewhere")).toBeNull();
		expect(screen.queryByRole("spinbutton")).toBeNull();
		expect(screen.queryByText("優惠券")).toBeNull();
		await waitFor(() =>
			expect(mocks.createPayment).toHaveBeenCalledWith({ orderNos: ["Q1"] }),
		);
	});

	it("asks for an address in the quoted district when there is none", async () => {
		mocks.addresses = [ADDRESS("elsewhere", "68000010", true)];
		mount();
		const link = await screen.findByText("新增桃園市中壢區的地址");
		expect(link.closest("a")?.getAttribute("href")).toContain("town=68000020");
		expect(screen.getByRole("button", { name: SUBMIT })).toHaveProperty(
			"disabled",
			true,
		);
	});

	it("cannot accept a quote that expired", async () => {
		mocks.previewQuote.mockResolvedValue(
			quoteResponse(QuoteAcceptability.EXPIRED),
		);
		mount();
		const back = await screen.findByText("回報價比較");
		expect(back.closest("a")?.getAttribute("href")).toBe(
			"/account/messages/assistant/c-1?view=quotes",
		);
		await new Promise((done) => setTimeout(done, 50));
		expect(screen.getByRole("button", { name: SUBMIT })).toHaveProperty(
			"disabled",
			true,
		);
	});

	it("goes to the payment page of the accepted order after a reload", async () => {
		mocks.createPayment.mockReturnValue(new Promise(() => {}));
		mount();
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.createPayment).toHaveBeenCalled());
		cleanup();
		mount();
		await waitFor(() =>
			expect(mocks.replace).toHaveBeenCalledWith("/orders/Q1"),
		);
		expect(mocks.accept).toHaveBeenCalledTimes(1);
	});

	it("retries an unanswered acceptance with the same request id", async () => {
		mocks.accept.mockRejectedValueOnce(new ConnectError("x", Code.Unavailable));
		mount();
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.accept).toHaveBeenCalledTimes(1));
		await pressWhenReady(SUBMIT);
		await waitFor(() => expect(mocks.accept).toHaveBeenCalledTimes(2));
		expect(mocks.accept.mock.calls[1][0].clientRequestId).toBe(
			mocks.accept.mock.calls[0][0].clientRequestId,
		);
	});

	it("stops with the server sentence when the quote is refused", async () => {
		mocks.accept.mockRejectedValue(
			reasoned("RFQ_RESPONSE_EXPIRED", "報價已過期", Code.FailedPrecondition),
		);
		mount();
		await pressWhenReady(SUBMIT);
		await screen.findByText("報價已過期");
		expect(screen.getByRole("button", { name: SUBMIT })).toHaveProperty(
			"disabled",
			true,
		);
	});
});
