// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	BuyerOrderSchema,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	PaymentSchema,
	PaymentStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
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
import { setPendingPurchase } from "@/lib/analytics/purchase-store";
import { messagesFor } from "@/lib/intl/config";
import { twd } from "@/tests/helpers/money";

const mocks = vi.hoisted(() => ({
	replace: vi.fn(),
	getOrder: vi.fn(),
	getPayment: vi.fn(),
	trackPurchase: vi.fn(),
}));

vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	useSearchParams: () => new URLSearchParams("order=O1&redirect_status=ok"),
}));
vi.mock("@/lib/connect/ordering", () => ({
	orderingAppClient: () => ({ getOrder: mocks.getOrder }),
}));
vi.mock("@/lib/connect/payment", () => ({
	paymentAppClient: () => ({ getPayment: mocks.getPayment }),
}));
vi.mock("@/lib/analytics/events", () => ({
	trackPurchase: mocks.trackPurchase,
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7" }),
}));
vi.mock("@/lib/navigation/use-observed-router", () => {
	const router = { replace: mocks.replace, push: vi.fn() };
	return { useObservedRouter: () => router };
});
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		children,
		href,
		onClick,
	}: {
		children?: React.ReactNode;
		href?: string;
		onClick?: () => void;
	}) =>
		href
			? React.createElement("a", { href }, children)
			: React.createElement("button", { type: "button", onClick }, children),
}));

import CheckoutSuccessClient from "./CheckoutSuccessClient";

function installOrders(statuses: Record<string, OrderStatus>) {
	mocks.getOrder.mockImplementation(async ({ orderNo }) => ({
		order: create(BuyerOrderSchema, {
			orderNo,
			status: statuses[orderNo],
			amounts: { payableAmount: twd(100) },
		}),
	}));
}

function installPayment(status: PaymentStatus) {
	mocks.getPayment.mockResolvedValue({
		payment: create(PaymentSchema, { orderNos: ["O1", "O2"], status }),
	});
}

function mount() {
	return render(
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages: messagesFor("zh-TW"),
			children: React.createElement(
				QueryClientProvider,
				{
					client: new QueryClient({
						defaultOptions: { queries: { retry: false } },
					}),
				},
				React.createElement(CheckoutSuccessClient),
			),
		}),
	);
}

beforeEach(() => {
	vi.resetAllMocks();
	sessionStorage.clear();
});

afterEach(cleanup);

describe("checkout result page", () => {
	it("lists every order of the payment and reports each purchase once across visits", async () => {
		installOrders({
			O1: OrderStatus.PAID,
			O2: OrderStatus.PAID,
		});
		installPayment(PaymentStatus.SUCCEEDED);
		setPendingPurchase(["O1", "O2"], "TWD");
		const first = mount();
		await screen.findByText("O2");
		await waitFor(() => expect(mocks.trackPurchase).toHaveBeenCalledTimes(2));
		first.unmount();
		setPendingPurchase(["O1", "O2"], "TWD");
		mount();
		await screen.findByText("O2");
		await new Promise((done) => setTimeout(done, 50));
		expect(mocks.trackPurchase).toHaveBeenCalledTimes(2);
		expect(mocks.replace).not.toHaveBeenCalled();
	});

	it("does not trust the return address while the server still waits for payment", async () => {
		installOrders({
			O1: OrderStatus.PENDING_PAYMENT,
			O2: OrderStatus.PENDING_PAYMENT,
		});
		installPayment(PaymentStatus.AWAITING_PAYMENT);
		setPendingPurchase(["O1", "O2"], "TWD");
		mount();
		await waitFor(() =>
			expect(mocks.replace).toHaveBeenCalledWith("/orders/O1"),
		);
		expect(mocks.trackPurchase).not.toHaveBeenCalled();
	});

	it("does not count a waiting order that the successful payment does not cover", async () => {
		installOrders({
			O1: OrderStatus.PENDING_PAYMENT,
			O2: OrderStatus.PENDING_PAYMENT,
			O3: OrderStatus.PENDING_PAYMENT,
		});
		installPayment(PaymentStatus.SUCCEEDED);
		setPendingPurchase(["O1", "O2", "O3"], "TWD");
		mount();
		await waitFor(() =>
			expect(mocks.replace).toHaveBeenCalledWith("/orders/O3"),
		);
		await new Promise((done) => setTimeout(done, 50));
		expect(mocks.trackPurchase).not.toHaveBeenCalled();
	});

	it("shows a failed read with a retry", async () => {
		installOrders({ O1: OrderStatus.PAID, O2: OrderStatus.PAID });
		installPayment(PaymentStatus.SUCCEEDED);
		mocks.getPayment.mockRejectedValueOnce(
			new ConnectError("付款讀取失敗", Code.Unavailable),
		);
		mount();
		await screen.findByText("服務暫時不可用", undefined, { timeout: 5000 });
		fireEvent.click(screen.getByRole("button", { name: "重試" }));
		await screen.findByText("O2", undefined, { timeout: 5000 });
	});
});
