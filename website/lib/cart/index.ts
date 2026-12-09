import type { Cart } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import {
	addCartItem as callAdd,
	removeCartItems as callRemove,
	setCartItemQuantity as callSetQuantity,
	fetchCart,
} from "./repo";

export { resolveProductSkuInput } from "./resolve";
export type { Cart, CartLine, CartStoreGroup } from "./types";

export interface CartInput {
	id: string;
	skuId?: string;
	productId?: string | number;
	name: string;
	price?: string | number;
	image?: string;
	unit?: string;
	href?: string;
	status?: string;
	sellerName?: string;
	sellerStoreId?: string;
	sellerLogoUrl?: string;
	quantity?: number;
}

export type ResolvedCartInput = CartInput & { skuId: string };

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

export async function addToCart(input: ResolvedCartInput): Promise<Cart> {
	const cart = await callAdd({
		skuId: input.skuId,
		quantity: Math.max(1, Number(input.quantity || 1)),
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
