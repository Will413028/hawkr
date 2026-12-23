// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	BuyerOrderSchema,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	PaymentSchema,
	PaymentStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { messagesFor } from "@/lib/intl/config";
import { twd } from "@/tests/helpers/money";

const mocks = vi.hoisted(() => ({
	replace: vi.fn(),
	getOrder: vi.fn(),
	createPayment: vi.fn(),
	getPayment: vi.fn(),
}));

vi.mock("@/lib/connect/ordering", () => ({
	orderingAppClient: () => ({ getOrder: mocks.getOrder }),
}));
vi.mock("@/lib/connect/payment", () => ({
	paymentAppClient: () => ({
		createPayment: mocks.createPayment,
		getPayment: mocks.getPayment,
	}),
}));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ status: "signedIn" }),
}));
vi.mock("@/lib/navigation/use-observed-router", () => {
	const router = { replace: mocks.replace, push: vi.fn() };
	return { useObservedRouter: () => router };
});
vi.mock("@stripe/stripe-js", () => ({ loadStripe: vi.fn(async () => null) }));
vi.mock("@stripe/react-stripe-js", () => ({
	Elements: ({ children }: { children: React.ReactNode }) => children,
	PaymentElement: () => null,
	useStripe: () => ({}),
	useElements: () => ({}),
}));
vi.mock("@/features/payments/components/PaymentStatusCard", () => ({
	default: ({ kind }: { kind: string }) =>
		React.createElement("p", null, `status:${kind}`),
}));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		children,
		href,
	}: {
		children?: React.ReactNode;
		href?: string;
	}) =>
		href
			? React.createElement("a", { href }, children)
			: React.createElement("button", { type: "button" }, children),
}));

import PaymentLandingClient from "./PaymentLandingClient";

function order(status: OrderStatus, dueInMinutes = 30) {
	return {
		order: create(BuyerOrderSchema, {
			orderNo: "O1",
			status,
			timeline: {
				paymentDueAt: timestampFromDate(
					new Date(Date.now() + dueInMinutes * 60_000),
				),
			},
		}),
	};
}

function payment(status: PaymentStatus) {
	return {
		payment: create(PaymentSchema, {
			orderNos: ["O1", "O2"],
			status,
			amount: twd(970),
			session: {
				provider: {
					case: "stripe",
					value: { clientSecret: "secret", publishableKey: "pk_test" },
				},
			},
		}),
	};
}

function mount() {
	render(
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages: messagesFor("zh-TW"),
			children: React.createElement(PaymentLandingClient, { orderNo: "O1" }),
		}),
	);
}

beforeEach(() => {
	vi.resetAllMocks();
	mocks.getOrder.mockResolvedValue(order(OrderStatus.PENDING_PAYMENT));
	mocks.getPayment.mockResolvedValue(payment(PaymentStatus.AWAITING_PAYMENT));
	mocks.createPayment.mockResolvedValue(
		payment(PaymentStatus.AWAITING_PAYMENT),
	);
});

afterEach(cleanup);

describe("payment page", () => {
	it("reopens the whole checkout group after a reload and shows its total", async () => {
		mount();
		await screen.findByText(/O1、O2/);
		expect(screen.getByText(/970/)).toBeTruthy();
		expect(mocks.createPayment).toHaveBeenCalledWith({
			orderNos: ["O1", "O2"],
		});
	});

	it("starts a payment for this order when none exists yet", async () => {
		const { Code, ConnectError } = await import("@connectrpc/connect");
		mocks.getPayment.mockRejectedValueOnce(
			new ConnectError("none", Code.NotFound),
		);
		mount();
		await waitFor(() =>
			expect(mocks.createPayment).toHaveBeenCalledWith({ orderNos: ["O1"] }),
		);
	});

	it("does not start a payment after the deadline", async () => {
		mocks.getOrder.mockResolvedValue(order(OrderStatus.PENDING_PAYMENT, -1));
		mount();
		await screen.findByText("付款期限已過，這筆訂單無法再付款。");
		expect(mocks.createPayment).not.toHaveBeenCalled();
	});

	it("sends a cancelled order to its detail page", async () => {
		mocks.getOrder.mockResolvedValue(order(OrderStatus.CANCELLED));
		mount();
		await waitFor(() =>
			expect(mocks.replace).toHaveBeenCalledWith("/account/orders/O1"),
		);
		expect(mocks.createPayment).not.toHaveBeenCalled();
	});

	it("sends a paid order to the result page without paying again", async () => {
		mocks.getOrder.mockResolvedValue(order(OrderStatus.PAID));
		mount();
		await waitFor(() =>
			expect(mocks.replace).toHaveBeenCalledWith("/checkout/success?order=O1"),
		);
		expect(mocks.createPayment).not.toHaveBeenCalled();
	});
});
