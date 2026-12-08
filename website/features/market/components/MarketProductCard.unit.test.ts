import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
/** @vitest-environment jsdom */

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MarketProductItem } from "@/lib/market/types";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import MarketProductCard from "./MarketProductCard";

vi.mock("@/components/shared/Link", () => ({
	default: (props: React.AnchorHTMLAttributes<HTMLAnchorElement>) =>
		React.createElement("a", props),
}));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/FavoriteButton", () => ({
	default: () => React.createElement("button", { type: "button" }, "收藏"),
}));
const addToCart = vi.hoisted(() => vi.fn());
vi.mock("@/components/shared/AddToCartButton", () => ({
	default: (props: {
		children: React.ReactNode;
		disabled: boolean;
		item: unknown;
		ariaLabel: string;
	}) =>
		React.createElement(
			"button",
			{
				type: "button",
				disabled: props.disabled,
				onClick: () => addToCart(props.item),
				"aria-label": props.ariaLabel,
			},
			props.children,
		),
}));
vi.mock("@/lib/analytics/events", () => ({ trackSelectItem: vi.fn() }));

const product: MarketProductItem = {
	id: "test-card",
	name: "測試商品",
	image: "/brand/logo-mark.svg",
	sellerName: "測試賣家",
	price: "NT$ 100",
	isOnSale: false,
	rating: null,
	reviews: 0,
	href: "/products/test-card",
	priceValue: 100,
	salesCount: 0,
	availability: ProductAvailability.IN_STOCK,
	defaultSkuId: "sku-1",
};
afterEach(() => {
	cleanup();
});

describe("MarketProductCard", () => {
	it("server-renders the complete card, eager image and the cart icon", () => {
		const host = document.createElement("div");
		host.innerHTML = renderToStaticMarkup(
			React.createElement(
				IntlTestWrapper,
				null,
				React.createElement(MarketProductCard, {
					product,
					imageLoading: "eager",
				}),
			),
		);
		expect(host.textContent).toContain("測試商品");
		expect(
			host
				.querySelector("[data-market-product-primary-link]")
				?.getAttribute("href"),
		).toBe(product.href);
		expect(host.querySelector("img")?.getAttribute("loading")).toBe("eager");
		expect(host.querySelector("img")?.getAttribute("fetchPriority")).toBe(
			"low",
		);
		const icon = host.querySelector(".market-product-card__cart-btn-icon");
		expect(icon?.getAttribute("data-icon-name")).toBe("bag");
		expect(icon?.getAttribute("aria-hidden")).toBe("true");
	});

	it("adds the single SKU straight to the cart", () => {
		render(React.createElement(MarketProductCard, { product }), {
			wrapper: IntlTestWrapper,
		});
		fireEvent.click(
			screen.getByRole("button", { name: /加入購物車：測試商品/ }),
		);
		expect(addToCart).toHaveBeenCalledWith(
			expect.objectContaining({
				productId: "test-card",
				skuId: "sku-1",
				quantity: 1,
			}),
		);
	});

	it("sends a multi-SKU product to its page to choose a variant", () => {
		render(
			React.createElement(MarketProductCard, {
				product: { ...product, defaultSkuId: undefined },
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(screen.queryByRole("button", { name: /加入購物車/ })).toBeNull();
		expect(
			screen.getByRole("link", { name: /選擇規格/ }).getAttribute("href"),
		).toBe(product.href);
	});

	it("keeps a multi-SKU preview card inside the preview", () => {
		render(
			React.createElement(MarketProductCard, {
				product: { ...product, defaultSkuId: undefined },
				previewMode: true,
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(screen.queryByRole("link", { name: /選擇規格/ })).toBeNull();
		expect(
			(
				screen.getByRole("button", {
					name: "預覽模式：測試商品",
				}) as HTMLButtonElement
			).disabled,
		).toBe(true);
	});

	it("strikes through the compare-at price only when on sale", () => {
		const { container, rerender } = render(
			React.createElement(MarketProductCard, {
				product: { ...product, isOnSale: true, originalPrice: "NT$ 150" },
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(container.querySelector("s")?.textContent).toBe("NT$ 150");
		rerender(React.createElement(MarketProductCard, { product }));
		expect(container.querySelector("s")).toBeNull();
	});

	it("shows the restock control for sold-out products and a disabled cart for preview", () => {
		const view = render(
			React.createElement(MarketProductCard, {
				product: { ...product, availability: ProductAvailability.OUT_OF_STOCK },
			}),
			{ wrapper: IntlTestWrapper },
		);
		const restock = screen.getByRole("link", { name: /補貨通知/ });
		expect(restock.getAttribute("href")).toBe(product.href);
		expect(restock.textContent).toContain("補貨通知");
		expect(screen.queryByRole("button", { name: /加入購物車/ })).toBeNull();
		expect(view.container.textContent).toContain("已售完");
		view.rerender(
			React.createElement(MarketProductCard, { product, previewMode: true }),
		);
		expect(
			(screen.getByRole("button", { name: /預覽模式/ }) as HTMLButtonElement)
				.disabled,
		).toBe(true);
		expect(
			view.container.querySelector(".market-product-card__cart-btn-icon"),
		).not.toBeNull();
	});

	it("labels a discontinued product without restock or cart controls", () => {
		const view = render(
			React.createElement(MarketProductCard, {
				product: { ...product, availability: ProductAvailability.DISCONTINUED },
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(screen.queryByRole("link", { name: /補貨通知/ })).toBeNull();
		expect(screen.queryByRole("button", { name: /加入購物車/ })).toBeNull();
		expect(view.container.textContent).toContain("已停售");
		expect(view.container.textContent).not.toContain("已售完");
	});

	it("treats a card without availability as having no status label", () => {
		const view = render(
			React.createElement(MarketProductCard, {
				product: {
					...product,
					availability: ProductAvailability.UNSPECIFIED,
					salesCount: 12,
				},
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(view.container.textContent).not.toContain("｜");
	});
});
