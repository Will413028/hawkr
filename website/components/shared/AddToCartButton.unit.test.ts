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

const { addToCart } = vi.hoisted(() => ({ addToCart: vi.fn() }));

vi.mock("@/lib/cart", () => ({ addToCart }));
vi.mock("@/lib/auth/useAuthGate", () => ({
	useAuthGate: () => ({
		authGate: (callback: () => void) => callback(),
		authWaiting: false,
	}),
}));
vi.mock("@/lib/state/use-login-required-overlay", () => ({
	useLoginRequiredOverlay: () => vi.fn(),
}));
vi.mock("@/lib/analytics/events", () => ({ trackAddToCart: vi.fn() }));
vi.mock("@/lib/cart/flyToCart", () => ({ flyToCart: vi.fn() }));
vi.mock("@/components/shared/CartSnackbar", () => ({ emitCartToast: vi.fn() }));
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
	it("passes the item's SKU directly to addToCart", async () => {
		const item = {
			id: "product-1",
			skuId: "sku-1",
			name: "測試商品",
		};
		addToCart.mockResolvedValue({});
		render(React.createElement(AddToCartButton, { item }));

		fireEvent.click(screen.getByRole("button", { name: /加入購物車/ }));

		await waitFor(() => expect(addToCart).toHaveBeenCalledWith(item));
		expect(addToCart.mock.calls[0][0].skuId).toBe(item.skuId);
	});
});
