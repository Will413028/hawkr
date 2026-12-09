// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import {
	CartLineSchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const checkoutMocks = vi.hoisted(() => ({
	emptySkuIds: [] as readonly string[],
	cartValue: undefined as Record<string, unknown> | undefined,
	readCheckoutDraft: vi.fn(),
	previewCheckout: vi.fn(),
	selections: [] as readonly (readonly string[])[],
}));

vi.mock("@/lib/hooks/useCart", () => ({
	EMPTY_SKU_IDS: checkoutMocks.emptySkuIds,
	useCart: (selectedSkuIds: readonly string[]) => {
		checkoutMocks.selections = [...checkoutMocks.selections, selectedSkuIds];
		return checkoutMocks.cartValue;
	},
}));
vi.mock("@/lib/checkout/draft", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/lib/checkout/draft")>()),
	readCheckoutDraft: checkoutMocks.readCheckoutDraft,
}));
vi.mock("@/lib/checkout/repo", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/lib/checkout/repo")>()),
	previewCheckout: checkoutMocks.previewCheckout,
}));
vi.mock("@/features/invoices/checkout/CheckoutInvoiceSection", () => ({
	CheckoutInvoiceSection: () => null,
}));

const auth = vi.hoisted(() => ({
	value: {
		identity: null as { accountId: string; isSeller: boolean } | null,
		status: "unknown",
		activeRole: null as string | null,
	},
}));
vi.mock("@/lib/auth/context", () => ({ useAuth: () => auth.value }));
vi.mock("@/lib/auth/zone-identity", () => ({
	useZoneIdentity: () => ({ accountId: "7", isSeller: false }),
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock("@/components/shared/Link", () => ({
	default: (props: { children?: React.ReactNode }) =>
		React.createElement("a", null, props.children),
}));

import messages from "@/messages/zh-TW.json";
import CheckoutClient, { transientReducer } from "./CheckoutClient";

afterEach(cleanup);

beforeEach(() => {
	checkoutMocks.selections = [];
	checkoutMocks.readCheckoutDraft.mockReturnValue(null);
	checkoutMocks.previewCheckout.mockReturnValue(new Promise(() => {}));
	checkoutMocks.cartValue = {
		groups: [],
		items: [],
		loading: true,
		refreshing: false,
		selectionPreviewReady: false,
		error: null,
		refresh: vi.fn(),
	};
	auth.value = { identity: null, status: "unknown", activeRole: null };
});

describe("CheckoutClient before the root auth state has an answer", () => {
	it("settles instead of re-rendering itself forever", async () => {
		let commits = 0;
		const client = new QueryClient();
		render(
			React.createElement(NextIntlClientProvider, {
				locale: "zh-TW",
				messages,
				children: React.createElement(
					QueryClientProvider,
					{ client },
					React.createElement(
						React.Profiler,
						{
							id: "checkout",
							onRender: () => {
								commits++;
								if (commits > 100) throw new Error("render loop");
							},
						},
						React.createElement(CheckoutClient),
					),
				),
			}),
		);
		await screen.findByText("正在讀取結帳資料…");
		await new Promise((done) => setTimeout(done, 100));
		const settled = commits;
		await new Promise((done) => setTimeout(done, 100));
		expect(commits).toBe(settled);
		expect(settled).toBeLessThan(10);
		expect(checkoutMocks.selections.length).toBeGreaterThan(1);
		expect(
			checkoutMocks.selections.every(
				(selection) => selection === checkoutMocks.selections[0],
			),
		).toBe(true);
	});
});

describe("CheckoutClient cart read errors", () => {
	it("keeps the form mounted during a failed background read and retries the cart", async () => {
		const refresh = vi.fn();
		const line = create(CartLineSchema, {
			skuId: "sku-1",
			productId: "product-1",
			title: "商品",
			quantity: 1,
			availableQuantity: 2,
			price: BigInt(100),
		});
		checkoutMocks.cartValue = {
			groups: [
				create(CartStoreGroupSchema, {
					lines: [line],
					selectedSubtotal: BigInt(100),
				}),
			],
			items: [line],
			loading: false,
			refreshing: true,
			selectionPreviewReady: false,
			error: "cart read failed",
			refresh,
		};
		checkoutMocks.readCheckoutDraft.mockReturnValue({
			version: 2,
			createdAt: 1,
			validateAt: 1,
			seller: { key: "store-1", name: "店家" },
			selectedSkuIds: ["sku-1"],
			deliveryTemp: "frozen",
			recipient: { name: "買家", phone: "0900000000", line: "地址" },
			note: "",
		});
		auth.value = {
			identity: { accountId: "buyer-1", isSeller: false },
			status: "signedIn",
			activeRole: "buyer",
		};

		const client = new QueryClient();
		render(
			React.createElement(NextIntlClientProvider, {
				locale: "zh-TW",
				messages,
				children: React.createElement(
					QueryClientProvider,
					{ client },
					React.createElement(CheckoutClient),
				),
			}),
		);

		const alert = await screen.findByRole("alert");
		expect(alert.textContent).toContain("cart read failed");
		expect(screen.getAllByText("收件資料").length).toBeGreaterThan(0);
		fireEvent.click(screen.getByRole("button", { name: "重試" }));
		expect(refresh).toHaveBeenCalledTimes(1);
	});
});

describe("transientReducer SET", () => {
	it("returns the same state when the patch changes no field", () => {
		const state = transientReducer(undefined as never, { type: "NEW_ATTEMPT" });
		expect(
			transientReducer(state, { type: "SET", patch: { submitting: false } }),
		).toBe(state);
		expect(
			transientReducer(state, {
				type: "SET",
				patch: { preview: null, previewNonce: 0 },
			}),
		).toBe(state);
	});

	it("returns a new state when any field changes", () => {
		const state = transientReducer(undefined as never, { type: "NEW_ATTEMPT" });
		const next = transientReducer(state, {
			type: "SET",
			patch: { submitting: true },
		});
		expect(next).not.toBe(state);
		expect(next.submitting).toBe(true);
	});
});
