// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { LocalizedMessageSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	type CartLine,
	CartLineSchema,
	CartLineUnavailabilitySchema,
	CartLineUnavailableReason,
	CartSchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { StoreCardSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => {
	const values = new Map<string, string>();
	Object.defineProperty(globalThis, "localStorage", {
		configurable: true,
		value: {
			getItem: (key: string) => values.get(key) ?? null,
			setItem: (key: string, value: string) => void values.set(key, value),
			removeItem: (key: string) => void values.delete(key),
		},
	});
	return {
		values,
		auth: {
			status: "signedIn",
			identity: { accountId: "buyer", isSeller: false },
			activeRole: "buyer",
		},
		cart: null as unknown,
		updateQty: vi.fn(),
		couponArgs: [] as Array<{
			storeId: string | null;
			orderAmount: bigint;
			currency: string | null;
		}>,
	};
});

vi.mock("@/lib/auth/context", () => ({ useAuth: () => state.auth }));
vi.mock("@/lib/hooks/useCart", () => ({ useCart: () => state.cart }));
vi.mock("@/lib/hooks/useAddresses", () => ({
	useAddresses: () => ({ addresses: [], defaultAddress: null, loading: false }),
}));
vi.mock("@/lib/hooks/useCartCoupons", () => ({
	useCartCoupons: (args: (typeof state.couponArgs)[number]) => {
		state.couponArgs.push(args);
		return { coupons: [], loading: false, error: null, refresh: vi.fn() };
	},
}));
vi.mock("@/lib/hooks/useCheckoutValidation", () => ({
	useCheckoutValidation: () => ({
		loading: false,
		error: null,
		errorCode: 0,
		valid: true,
		validationErrors: [],
		deliveryTempIntersection: null,
	}),
}));
vi.mock("@/lib/seller/useStoreCardViews", () => ({
	useStoreCardText: () => ({
		paused: "paused",
		closed: "closed",
		closedStore: "store",
	}),
}));
vi.mock("@/lib/analytics/events", () => ({
	trackRemoveFromCart: vi.fn(),
	trackViewCart: vi.fn(),
}));
vi.mock("@/lib/cart/saved", () => ({
	getSavedItems: () => [],
	removeSavedItem: vi.fn(),
	saveItem: vi.fn(),
}));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/AppImage", () => ({ default: () => null }));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/CartSnackbar", () => ({ emitCartToast: vi.fn() }));
vi.mock("@/components/shared/Link", () => ({
	default: (props: { children?: React.ReactNode; href?: string }) =>
		React.createElement("a", { href: props.href }, props.children),
}));
vi.mock("@/components/shared/ZoneUnavailable", () => ({ default: () => null }));
vi.mock("@/components/ui/Button", async () => {
	const React = await import("react");
	return {
		default: (props: Record<string, unknown>) => {
			const {
				children,
				variant,
				color,
				size,
				radius,
				isIconOnly,
				isLoading,
				loadingLabel,
				loadingReservationLabel,
				loadingIndicator,
				startContent,
				endContent,
				...attributes
			} = props;
			return React.createElement(
				"button",
				attributes as React.ButtonHTMLAttributes<HTMLButtonElement>,
				children as React.ReactNode,
			);
		},
	};
});
vi.mock("@/components/shared/AddressPickerSheet", () => ({
	AddressPickerSheet: () => null,
}));
vi.mock("@/features/cart/components/AddressTargetRow", () => ({
	AddressTargetRow: () => null,
}));
vi.mock("@/features/cart/components/CouponSelectionSheet", () => ({
	CouponSelectionSheet: () => null,
}));
vi.mock("./components/CartPageHeader", () => ({ CartPageHeader: () => null }));

import { NextIntlClientProvider } from "next-intl";
import { useCartUiStore } from "@/features/cart/cartUiStore";
import { messagesFor } from "@/lib/intl/config";
import { twd } from "@/tests/helpers/money";
import CartClient from "./CartClient";

function installCart(
	quantity: number,
	maxQuantity: number,
	options: {
		availableQuantity?: number;
		maxQuantityMessage?: string;
		unavailability?: CartLine["unavailability"];
	} = {},
) {
	const item = create(CartLineSchema, {
		skuId: "sku-quantity",
		productId: "product-quantity",
		title: "上限測試商品",
		quantity,
		availableQuantity: options.availableQuantity ?? 50,
		maxQuantity,
		maxQuantityMessage:
			maxQuantity > 0
				? create(LocalizedMessageSchema, {
						locale: "zh-TW",
						message:
							options.maxQuantityMessage ??
							`同一個規格在購物車裡最多 ${maxQuantity} 件`,
					})
				: undefined,
		unavailability: options.unavailability,
	});
	const group = create(CartStoreGroupSchema, {
		store: create(StoreCardSchema, { id: "store-quantity", name: "測試店家" }),
		lines: [item],
		selectedSubtotal: twd(100),
	});
	const cart = {
		cart: create(CartSchema, { groups: [group] }),
		groups: [group],
		items: [item],
		totalQuantity: quantity,
		loading: false,
		refreshing: false,
		selectionPreviewReady: true,
		error: null,
		refresh: vi.fn(async () => {}),
		add: vi.fn(async () => ({ ok: true })),
		updateQty: state.updateQty,
		remove: vi.fn(async () => ({ ok: true })),
		clear: vi.fn(async () => ({ ok: true })),
	};
	state.cart = cart;
	state.updateQty.mockImplementation(async (_skuId: string, next: number) => {
		item.quantity = next;
		return { ok: true };
	});
	return item;
}

beforeEach(() => {
	state.values.clear();
	state.auth = {
		status: "signedIn",
		identity: { accountId: "buyer", isSeller: false },
		activeRole: "buyer",
	};
	state.updateQty.mockReset();
	state.couponArgs.length = 0;
	useCartUiStore.setState({
		coupon: null,
		note: "",
		selected: {},
		selectedAddressId: null,
		addressPickerOpen: false,
		clearing: false,
		couponSheetOpen: false,
		lastValidateAt: 0,
		validationRefreshNonce: 0,
	});
});

afterEach(cleanup);

function renderCart() {
	render(
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages: messagesFor("zh-TW"),
			children: React.createElement(CartClient),
		}),
	);
}

describe("CartClient quantity limits", () => {
	it("asks for coupons in the currency of the active cart group", async () => {
		installCart(2, 7);
		renderCart();
		await screen.findByRole("spinbutton", { name: "上限測試商品 數量" });
		await waitFor(() =>
			expect(state.couponArgs.at(-1)).toMatchObject({
				storeId: "store-quantity",
				orderAmount: BigInt(100),
				currency: "TWD",
			}),
		);
	});

	it("clamps a typed quantity through commitQty and disables increment at the server maximum", async () => {
		const item = installCart(6, 7);
		renderCart();
		const quantity = await screen.findByRole("spinbutton", {
			name: "上限測試商品 數量",
		});
		const hintId = quantity.getAttribute("aria-describedby");
		expect(hintId).not.toBeNull();
		const hint = document.getElementById(hintId ?? "");
		if (!hint) throw new Error("quantity hint was not rendered");
		expect(hint.textContent).toBe("");
		expect(hint.id).toBe(hintId);
		fireEvent.change(quantity, { target: { value: "200" } });
		fireEvent.blur(quantity);
		await waitFor(() =>
			expect(state.updateQty).toHaveBeenCalledWith("sku-quantity", 7),
		);
		await waitFor(() => expect((quantity as HTMLInputElement).value).toBe("7"));
		const increment = screen.getByRole("button", {
			name: "增加 上限測試商品 數量",
		});
		expect((increment as HTMLButtonElement).disabled).toBe(true);
		expect(hint.textContent).toContain("同一個規格在購物車裡最多 7 件");
		expect(hint.className).toContain("cart-type-support");
		expect(hint.className).not.toContain("cart-tile__badge");
		expect(document.getElementById(hintId ?? "")?.textContent).toContain(
			"同一個規格在購物車裡最多 7 件",
		);
		expect(item.quantity).toBe(7);
	});

	it("clamps the stepper through directUpdateQty to the server maximum", async () => {
		const stockMessage = "這個商品規格目前只剩 3 件";
		const item = installCart(10, 3, {
			availableQuantity: 3,
			maxQuantityMessage: stockMessage,
			unavailability: create(CartLineUnavailabilitySchema, {
				reason: CartLineUnavailableReason.INSUFFICIENT_STOCK,
				message: create(LocalizedMessageSchema, {
					locale: "zh-TW",
					message: stockMessage,
				}),
			}),
		});
		renderCart();
		const decrement = await screen.findByRole("button", {
			name: "減少 上限測試商品 數量",
		});
		fireEvent.click(decrement);
		const quantity = await screen.findByRole("spinbutton", {
			name: "上限測試商品 數量",
		});
		await waitFor(() =>
			expect(state.updateQty).toHaveBeenCalledWith("sku-quantity", 3),
		);
		await waitFor(() => expect(item.quantity).toBe(3));
		expect(screen.getByText(stockMessage)).toBeTruthy();
		expect(screen.getAllByText(stockMessage)).toHaveLength(1);
		expect(
			document.getElementById(quantity.getAttribute("aria-describedby") ?? "")
				?.textContent,
		).toBe("");
	});

	it("keeps the live region available without a max message", async () => {
		const item = installCart(6, 7);
		renderCart();
		const quantity = await screen.findByRole("spinbutton", {
			name: "上限測試商品 數量",
		});
		const status = document.getElementById(
			quantity.getAttribute("aria-describedby") ?? "",
		);
		if (!status) throw new Error("quantity hint was not rendered");
		expect(status.textContent).toBe("");
		expect(quantity.getAttribute("aria-describedby")).toBe(status.id);
		expect(item.quantity).toBe(6);
	});

	it("disables all quantity controls at zero so no remove confirmation can run", async () => {
		installCart(1, 0);
		const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
		renderCart();
		const quantity = await screen.findByRole("spinbutton", {
			name: "上限測試商品 數量",
		});
		const status = document.getElementById(
			quantity.getAttribute("aria-describedby") ?? "",
		);
		if (!status) throw new Error("quantity hint was not rendered");
		expect(status.textContent).toBe("");
		expect(quantity.getAttribute("aria-describedby")).toBe(status.id);
		const decrement = screen.getByRole("button", {
			name: "減少 上限測試商品 數量",
		}) as HTMLButtonElement;
		const increment = screen.getByRole("button", {
			name: "增加 上限測試商品 數量",
		}) as HTMLButtonElement;
		expect((quantity as HTMLInputElement).disabled).toBe(true);
		expect(decrement.disabled).toBe(true);
		expect(increment.disabled).toBe(true);
		fireEvent.click(decrement);
		fireEvent.click(increment);
		expect(state.updateQty).not.toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
	});
});
