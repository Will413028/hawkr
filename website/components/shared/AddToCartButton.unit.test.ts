/** @vitest-environment jsdom */

import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import AddToCartButton from "./AddToCartButton";

const { addToCart, findCartLineInCart } = vi.hoisted(() => ({
	addToCart: vi.fn(),
	findCartLineInCart: vi.fn(
		(cart: { groups: { lines: { skuId: string }[] }[] }, skuId: string) => {
			for (const group of cart.groups) {
				const line = group.lines.find((item) => item.skuId === skuId);
				if (line) return { line, group };
			}
			return undefined;
		},
	),
}));
const trackAddToCart = vi.hoisted(() => vi.fn());
const emitCartToast = vi.hoisted(() => vi.fn());

vi.mock("@/lib/cart", () => ({ addToCart, findCartLineInCart }));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ switchRole: () => true }),
}));
vi.mock("@/lib/auth/useAuthGate", () => ({
	useAuthGate: () => ({
		authGate: (callback: (snapshot: { activeRole: "buyer" }) => void) =>
			callback({ activeRole: "buyer" }),
		authWaiting: false,
	}),
}));
vi.mock("@/lib/state/use-login-required-overlay", () => ({
	useLoginRequiredOverlay: () => vi.fn(),
}));
vi.mock("@/lib/analytics/events", () => ({ trackAddToCart }));
vi.mock("@/lib/cart/flyToCart", () => ({ flyToCart: vi.fn() }));
vi.mock("@/components/shared/CartSnackbar", () => ({ emitCartToast }));
vi.mock("@/lib/connect/error-text", () => ({ actionErrorText: vi.fn() }));
vi.mock("@/lib/i18n/ui-text", () => ({ useDefaultErrorText: () => ({}) }));
vi.mock("@/components/shared/AuthGateWaitModal", () => ({
	default: () => null,
}));

afterEach(() => {
	cleanup();
	vi.clearAllMocks();
});

describe("AddToCartButton", () => {
	it("passes its SKU and added quantity to addToCart", async () => {
		const line = {
			skuId: "sku-1",
			productId: "product-1",
			title: "測試商品",
			price: BigInt(25),
			quantity: 4,
		};
		const group = { store: { name: "測試賣家" }, lines: [line] };
		addToCart.mockResolvedValue({ groups: [group] });
		render(
			React.createElement(AddToCartButton, {
				skuId: "sku-1",
				quantity: 1,
				ariaLabel: "加入購物車：測試商品",
			}),
		);

		fireEvent.click(
			screen.getByRole("button", { name: "加入購物車：測試商品" }),
		);

		await waitFor(() => expect(addToCart).toHaveBeenCalledWith("sku-1", 1));
		expect(trackAddToCart).toHaveBeenCalledWith(line, "測試賣家", 1);
		expect(emitCartToast).toHaveBeenCalledWith({
			message: "已加入購物車：測試商品",
		});
	});

	it("shows a generic success toast and does not track when the line is missing", async () => {
		addToCart.mockResolvedValue({ groups: [{ store: undefined, lines: [] }] });
		render(React.createElement(AddToCartButton, { skuId: "sku-missing" }));

		fireEvent.click(screen.getByRole("button", { name: /加入購物車/ }));

		await waitFor(() =>
			expect(addToCart).toHaveBeenCalledWith("sku-missing", 1),
		);
		expect(trackAddToCart).not.toHaveBeenCalled();
		expect(emitCartToast).toHaveBeenCalledWith({});
	});
});
