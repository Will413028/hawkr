import { authedFetch } from "../api/client";
import type { CartSummary } from "./types";

export async function fetchCart(): Promise<CartSummary> {
	const env = await authedFetch<CartSummary | { groups?: never }>(
		"/public/carts",
		{ method: "GET" },
	);
	const data = env.data as CartSummary | undefined;
	return {
		groups: data?.groups ?? [],
		totalItems: data?.totalItems ?? 0,
		estimatedTotalAmount: data?.estimatedTotalAmount ?? "0",
	};
}

export interface AddCartItemBody {
	skuId: string;
	quantity: number;
}

export async function addCartItem({
	skuId,
	quantity,
}: AddCartItemBody): Promise<{ totalItems: number }> {
	const env = await authedFetch<{ totalItems?: string | number }>(
		"/public/carts/items",
		{
			method: "POST",
			json: { skuId, quantity: String(quantity) },
		},
	);
	return { totalItems: Number(env.data?.totalItems ?? 0) };
}

export async function setCartItemQuantity(
	skuId: string,
	quantity: number,
): Promise<{ totalItems: number }> {
	const env = await authedFetch<{ totalItems?: string | number }>(
		`/public/carts/items/${encodeURIComponent(skuId)}/quantity`,
		{
			method: "PUT",
			json: { quantity: String(quantity) },
		},
	);
	return { totalItems: Number(env.data?.totalItems ?? 0) };
}

export async function removeCartItem(
	skuId: string,
): Promise<{ totalItems: number }> {
	const env = await authedFetch<{ totalItems?: number }>(
		`/public/carts/items/${encodeURIComponent(skuId)}`,
		{ method: "DELETE" },
	);
	return { totalItems: env.data?.totalItems ?? 0 };
}
