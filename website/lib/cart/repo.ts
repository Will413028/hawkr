import type { Cart } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { cartAppClient } from "@/lib/connect/cart";

function requireCart(cart: Cart | undefined): Cart {
	if (!cart) throw new Error();
	return cart;
}

export async function fetchCart(
	selectedSkuIds: readonly string[] = [],
): Promise<Cart> {
	const response = await cartAppClient().getCart({
		selectedSkuIds: [...selectedSkuIds],
	});
	return requireCart(response.cart);
}

export interface AddCartItemBody {
	skuId: string;
	quantity: number;
}

export async function addCartItem({
	skuId,
	quantity,
}: AddCartItemBody): Promise<Cart> {
	const response = await cartAppClient().addCartItem({ skuId, quantity });
	return requireCart(response.cart);
}

export async function setCartItemQuantity(
	skuId: string,
	quantity: number,
): Promise<Cart> {
	const response = await cartAppClient().updateCartItemQuantity({
		skuId,
		quantity,
	});
	return requireCart(response.cart);
}

export async function removeCartItems(
	skuIds: readonly string[],
): Promise<Cart> {
	const response = await cartAppClient().removeCartItems({
		skuIds: [...skuIds],
	});
	return requireCart(response.cart);
}

export async function setShippingSelection(
	storeId: string,
	optionHandle: string,
	selectedSkuIds: readonly string[],
): Promise<Cart> {
	const response = await cartAppClient().setShippingSelection({
		storeId,
		optionHandle,
		selectedSkuIds: [...selectedSkuIds],
	});
	return requireCart(response.cart);
}
