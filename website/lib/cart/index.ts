import {
	addCartItem as bAdd,
	removeCartItem as bRemove,
	setCartItemQuantity as bSet,
	fetchCart,
} from "./repo";
import {
	type CartItem as CartItemType,
	flattenGroups,
	parsePriceValue as parsePrice,
} from "./types";

export type CartItem = CartItemType;

export type CartInput = {
	id: string;
	skuId?: string;
	productId?: string | number;
	name: string;
	price?: string;
	image?: string;
	unit?: string;
	href?: string;
	status?: string;
	sellerName?: string;
	sellerStoreId?: string;
	sellerLogoUrl?: string;
	quantity?: number;
};

export const CART_UPDATED_EVENT = "hawkr:cart-updated";

export class CartError extends Error {
	constructor(
		message: string,
		public code?: number,
		public status?: number,
		public payload?: unknown,
	) {
		super(message);
		this.name = "CartError";
	}
}

function extractStatus(err: unknown): number | undefined {
	if (err && typeof err === "object" && "status" in err) {
		const v = (err as { status?: unknown }).status;
		return typeof v === "number" ? v : undefined;
	}
	return undefined;
}

function extractCode(err: unknown): number | undefined {
	if (err && typeof err === "object" && "code" in err) {
		const v = (err as { code?: unknown }).code;
		return typeof v === "number" ? v : undefined;
	}
	return undefined;
}

function wrapApiError(err: unknown, fallbackMessage: string): CartError {
	return new CartError(
		err instanceof Error ? err.message : fallbackMessage,
		extractCode(err),
		extractStatus(err),
		err,
	);
}

function broadcastCartChanged() {
	if (typeof window === "undefined") return;
	window.dispatchEvent(new CustomEvent(CART_UPDATED_EVENT));
}

export async function loadCart(): Promise<CartItem[]> {
	try {
		const summary = await fetchCart();
		return flattenGroups(summary.groups);
	} catch (err) {
		throw wrapApiError(err, "載入購物車失敗");
	}
}

export async function addToCart(input: CartInput): Promise<CartItem[]> {
	const skuId = String(input.skuId ?? input.id);
	const quantity = Math.max(1, Number(input.quantity || 1));
	try {
		await bAdd({ skuId, quantity });
	} catch (err) {
		throw wrapApiError(err, "加入購物車失敗");
	}
	const fresh = await loadCart();
	broadcastCartChanged();
	return fresh;
}

export async function setCartQuantity(
	skuId: string,
	quantity: number,
): Promise<CartItem[]> {
	const next = Math.max(0, Number(quantity || 0));
	try {
		if (next === 0) {
			await bRemove(skuId);
		} else {
			await bSet(skuId, next);
		}
	} catch (err) {
		throw wrapApiError(err, "更新購物車失敗");
	}
	const fresh = await loadCart();
	broadcastCartChanged();
	return fresh;
}

export async function removeFromCart(skuId: string): Promise<CartItem[]> {
	try {
		await bRemove(skuId);
	} catch (err) {
		throw wrapApiError(err, "移除商品失敗");
	}
	const fresh = await loadCart();
	broadcastCartChanged();
	return fresh;
}

export async function clearCart(): Promise<CartItem[]> {
	const current = await loadCart();
	if (current.length === 0) {
		return current;
	}
	await Promise.allSettled(current.map((it) => bRemove(it.skuId)));
	const fresh = await loadCart();
	broadcastCartChanged();
	return fresh;
}

export const parsePriceValue = parsePrice;
