// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { LocalizedMessageSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	CartLineSchema,
	CartLineUnavailabilitySchema,
	CartLineUnavailableReason,
	CartSchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { StoreCardSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const repository = vi.hoisted(() => ({
	addCartItem: vi.fn(),
	fetchCart: vi.fn(),
	removeCartItems: vi.fn(),
	setCartItemQuantity: vi.fn(),
}));

vi.mock("@/lib/cart/repo", () => repository);
vi.mock("@/lib/seller/useStoreCardViews", () => ({
	useStoreCardText: () => ({
		paused: "paused",
		closed: "closed",
		closedStore: "store",
	}),
}));
vi.mock("@/components/shared/AppImage", () => ({ default: () => null }));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/Link", () => ({ default: () => null }));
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

import { NextIntlClientProvider } from "next-intl";
import { addToCart } from "@/lib/cart";
import messages from "@/messages/zh-TW.json";
import { clampCartQuantity } from "./CartClient";
import { CartProductTile } from "./components/CartProductTile";
import { SellerGroupCard } from "./components/SellerGroupCard";

beforeEach(() => {
	vi.clearAllMocks();
	repository.addCartItem.mockResolvedValue(create(CartSchema, {}));
});

afterEach(cleanup);

describe("cart Connect contract", () => {
	it("sends the resolved SKU in the AddCartItem request", async () => {
		await addToCart({
			id: "product-7",
			productId: "product-7",
			skuId: "sku-7-selected",
			name: "Product",
			quantity: 2,
		});

		expect(repository.addCartItem).toHaveBeenCalledWith({
			skuId: "sku-7-selected",
			quantity: 2,
		});
	});

	it("renders the existing localized not configured shipping text", () => {
		const item = create(CartLineSchema, {
			skuId: "sku-1",
			productId: "product-1",
			title: "商品",
			quantity: 1,
			availableQuantity: 1,
			maxQuantity: 1,
			maxQuantityMessage: create(LocalizedMessageSchema, {
				locale: "zh-TW",
				message: "這個商品規格目前只剩 1 件",
			}),
		});
		const group = create(CartStoreGroupSchema, {
			store: create(StoreCardSchema, { id: "store-1", name: "店家" }),
			lines: [item],
			selectedSubtotal: BigInt(10),
			shippingFeePreview: { fee: { case: "notConfigured", value: true } },
		});
		const html = renderToStaticMarkup(
			React.createElement(
				NextIntlClientProvider,
				{
					locale: "zh-TW",
					messages,
					timeZone: "Asia/Taipei",
					children: null,
				},
				React.createElement(SellerGroupCard, {
					group,
					groupKey: "store-1",
					isLocked: false,
					selected: { "sku-1": true },
					editingQty: {},
					onToggleGroup: () => {},
					onToggleItem: () => {},
					onChangeQty: () => {},
					onCommitQty: () => {},
					onUpdateQty: () => {},
					onSaveForLater: () => {},
					onRemove: () => {},
				}),
			),
		);
		expect(html).toContain(messages.sellerShippingFee.latestUnconfigured);
	});

	it("renders the server message for unavailable cart lines", () => {
		const message = "此規格目前無法購買";
		const item = create(CartLineSchema, {
			skuId: "sku-1",
			productId: "product-1",
			title: "商品",
			quantity: 1,
			availableQuantity: 0,
			maxQuantity: 0,
			unavailability: create(CartLineUnavailabilitySchema, {
				reason: CartLineUnavailableReason.NOT_PURCHASABLE,
				message: create(LocalizedMessageSchema, {
					locale: "zh-TW",
					message,
				}),
			}),
		});
		const html = renderToStaticMarkup(
			React.createElement(CartProductTile, {
				item,
				isChecked: false,
				onCheck: () => {},
				onChangeQty: () => {},
				onCommitQty: () => {},
				onIncrement: () => {},
				onDecrement: () => {},
				onSaveForLater: () => {},
				onRemove: () => {},
			}),
		);
		expect(html).toContain(message);
	});

	it("uses the server maximum to clamp quantity and displays its message", () => {
		const cappedItem = create(CartLineSchema, {
			skuId: "sku-1",
			productId: "product-1",
			title: "商品",
			quantity: 7,
			availableQuantity: 50,
			maxQuantity: 7,
			maxQuantityMessage: create(LocalizedMessageSchema, {
				locale: "zh-TW",
				message: "同一個規格在購物車裡最多 7 件",
			}),
		});
		const cappedHtml = renderToStaticMarkup(
			React.createElement(CartProductTile, {
				item: cappedItem,
				isChecked: false,
				onCheck: () => {},
				onChangeQty: () => {},
				onCommitQty: () => {},
				onIncrement: () => {},
				onDecrement: () => {},
				onSaveForLater: () => {},
				onRemove: () => {},
			}),
		);
		const cappedInput =
			cappedHtml.match(/<input\b[^>]*type="number"[^>]*>/)?.[0] ?? "";
		const cappedIncrement =
			cappedHtml.match(
				/<button\b[^>]*aria-label="增加 商品 數量"[^>]*>/,
			)?.[0] ?? "";
		expect(cappedInput).toContain('max="7"');
		expect(cappedIncrement).toContain("disabled");
		expect(cappedHtml).toContain("同一個規格在購物車裡最多 7 件");
		expect(cappedHtml).toContain('role="status"');
		expect(cappedHtml).toContain('aria-describedby="');
		expect(clampCartQuantity(8, cappedItem.maxQuantity)).toBe(7);

		const unavailableItem = create(CartLineSchema, {
			skuId: "sku-0",
			productId: "product-0",
			title: "沒有可買數量的商品",
			quantity: 1,
			availableQuantity: 50,
			maxQuantity: 0,
		});
		const onIncrement = vi.fn();
		const onDecrement = vi.fn();
		render(
			React.createElement(CartProductTile, {
				item: unavailableItem,
				isChecked: false,
				onCheck: () => {},
				onChangeQty: () => {},
				onCommitQty: () => {},
				onIncrement,
				onDecrement,
				onSaveForLater: () => {},
				onRemove: () => {},
			}),
		);
		const unavailableQuantity = screen.getByRole("spinbutton", {
			name: "沒有可買數量的商品 數量",
		}) as HTMLInputElement;
		const unavailableDecrement = screen.getByRole("button", {
			name: "減少 沒有可買數量的商品 數量",
		}) as HTMLButtonElement;
		const unavailableIncrement = screen.getByRole("button", {
			name: "增加 沒有可買數量的商品 數量",
		}) as HTMLButtonElement;
		expect(unavailableQuantity.disabled).toBe(true);
		expect(unavailableDecrement.disabled).toBe(true);
		expect(unavailableIncrement.disabled).toBe(true);

		const insufficientItem = create(CartLineSchema, {
			skuId: "sku-2",
			productId: "product-2",
			title: "不足庫存商品",
			quantity: 5,
			availableQuantity: 3,
			maxQuantity: 3,
			unavailability: create(CartLineUnavailabilitySchema, {
				reason: CartLineUnavailableReason.INSUFFICIENT_STOCK,
				message: create(LocalizedMessageSchema, {
					locale: "zh-TW",
					message: "這個商品規格目前只剩 3 件",
				}),
			}),
		});
		const insufficientHtml = renderToStaticMarkup(
			React.createElement(CartProductTile, {
				item: insufficientItem,
				isChecked: false,
				onCheck: () => {},
				onChangeQty: () => {},
				onCommitQty: () => {},
				onIncrement: () => {},
				onDecrement: () => {},
				onSaveForLater: () => {},
				onRemove: () => {},
			}),
		);
		const input =
			insufficientHtml.match(/<input\b[^>]*type="number"[^>]*>/)?.[0] ?? "";
		const increment =
			insufficientHtml.match(
				/<button\b[^>]*aria-label="增加 不足庫存商品 數量"[^>]*>/,
			)?.[0] ?? "";
		expect(input).toContain('max="3"');
		expect(input).not.toContain("disabled");
		expect(increment).toContain("disabled");
		render(
			React.createElement(CartProductTile, {
				item: insufficientItem,
				isChecked: false,
				onCheck: () => {},
				onChangeQty: () => {},
				onCommitQty: () => {},
				onIncrement: () => {},
				onDecrement: () => {},
				onSaveForLater: () => {},
				onRemove: () => {},
			}),
		);
		expect(screen.getAllByText("這個商品規格目前只剩 3 件")).toHaveLength(1);
		const decrement = screen.getByRole("button", {
			name: "減少 不足庫存商品 數量",
		});
		expect(decrement).toBeTruthy();
		expect((decrement as HTMLButtonElement).disabled).toBe(false);
	});

	it("disables quantity edits for unavailable reasons outside the allowed list", () => {
		const item = create(CartLineSchema, {
			skuId: "sku-3",
			productId: "product-3",
			title: "未知原因商品",
			quantity: 1,
			availableQuantity: 3,
			maxQuantity: 3,
			maxQuantityMessage: create(LocalizedMessageSchema, {
				locale: "zh-TW",
				message: "這個商品規格目前只剩 3 件",
			}),
			unavailability: create(CartLineUnavailabilitySchema, {
				reason: CartLineUnavailableReason.UNSPECIFIED,
			}),
		});
		render(
			React.createElement(CartProductTile, {
				item,
				isChecked: false,
				onCheck: () => {},
				onChangeQty: () => {},
				onCommitQty: () => {},
				onIncrement: () => {},
				onDecrement: () => {},
				onSaveForLater: () => {},
				onRemove: () => {},
			}),
		);
		const quantity = screen.getByRole("spinbutton", {
			name: "未知原因商品 數量",
		}) as HTMLInputElement;
		expect(quantity.disabled).toBe(true);
	});
});
