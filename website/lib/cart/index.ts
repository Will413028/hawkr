import type { Cart } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import {
	addCartItem as callAdd,
	removeCartItems as callRemove,
	setCartItemQuantity as callSetQuantity,
	setShippingSelection as callSetShipping,
	fetchCart,
} from "./repo";
import type { CartLine, CartStoreGroup } from "./types";

export type { Cart, CartLine, CartStoreGroup } from "./types";

export const CART_UPDATED_EVENT = "hawkr:cart-updated";

function broadcastCartChanged(cart: Cart) {
	if (typeof window === "undefined") return;
	window.dispatchEvent(new CustomEvent(CART_UPDATED_EVENT, { detail: cart }));
}

export async function loadCart(
	selectedSkuIds: readonly string[] = [],
): Promise<Cart> {
	return fetchCart(selectedSkuIds);
}

export function findCartLineInCart(
	cart: Cart,
	skuId: string,
): { line: CartLine; group: CartStoreGroup } | undefined {
	for (const group of cart.groups) {
		const line = group.lines.find((item) => item.skuId === skuId);
		if (line) return { line, group };
	}
	return undefined;
}

export async function addToCart(
	skuId: string,
	quantity: number,
): Promise<Cart> {
	const cart = await callAdd({
		skuId,
		quantity: Math.max(1, Number(quantity || 1)),
	});
	broadcastCartChanged(cart);
	return cart;
}

export async function setCartQuantity(
	skuId: string,
	quantity: number,
): Promise<Cart> {
	const next = Math.max(0, Number(quantity || 0));
	const cart =
		next === 0 ? await callRemove([skuId]) : await callSetQuantity(skuId, next);
	broadcastCartChanged(cart);
	return cart;
}

export async function removeFromCart(skuId: string): Promise<Cart> {
	const cart = await callRemove([skuId]);
	broadcastCartChanged(cart);
	return cart;
}

export async function clearCart(skuIds: readonly string[]): Promise<Cart> {
	const cart = await callRemove(skuIds);
	broadcastCartChanged(cart);
	return cart;
}

export async function chooseShipping(
	storeId: string,
	optionHandle: string,
	selectedSkuIds: readonly string[],
): Promise<Cart> {
	return callSetShipping(storeId, optionHandle, selectedSkuIds);
}
