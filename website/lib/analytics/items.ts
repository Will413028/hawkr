import type { CartInput, CartLine, CartStoreGroup } from "@/lib/cart";
import type { MarketProductItem } from "@/lib/market/types";
import type { OrderItem } from "@/lib/orders/types";
import type { GA4Item } from "./types";

function compact(item: GA4Item): GA4Item {
	for (const k of Object.keys(item) as (keyof GA4Item)[]) {
		if (item[k] === undefined) delete item[k];
	}
	return item;
}

export function marketItemToGA4(p: MarketProductItem, index?: number): GA4Item {
	return compact({
		item_id: String(p.id),
		item_name: p.name,
		price: p.priceValue || undefined,
		item_brand: p.sellerName || undefined,
		affiliation: p.sellerName || undefined,
		index,
	});
}

export function numericAmount(
	value: string | number | undefined,
): number | undefined {
	if (value === undefined) return undefined;
	const amount = typeof value === "number" ? value : Number(value);
	return Number.isFinite(amount) ? amount : undefined;
}

export function cartItemToGA4(it: CartLine, sellerName?: string): GA4Item {
	return compact({
		item_id: String(it.productId || it.skuId),
		item_name: it.title,
		price: it.price === undefined ? undefined : Number(it.price),
		quantity: it.quantity,
		item_variant: it.skuId || undefined,
		item_brand: sellerName || undefined,
		affiliation: sellerName || undefined,
	});
}

export function cartInputToGA4(input: CartInput, quantity: number): GA4Item {
	const price = numericAmount(input.price);
	return compact({
		item_id: String(input.productId ?? input.id),
		item_name: input.name,
		price: price || undefined,
		quantity,
		item_variant: String(input.skuId ?? input.id),
		item_brand: input.sellerName || undefined,
		affiliation: input.sellerName || undefined,
	});
}

export function orderItemToGA4(it: OrderItem): GA4Item {
	const price = numericAmount(it.price);
	return compact({
		item_id: String(it.productId),
		item_name: it.name,
		price: price || undefined,
		quantity: Number(it.quantity) || undefined,
		item_variant: it.skuId || undefined,
	});
}

export function cartGroupsToGA4(groups: CartStoreGroup[]): GA4Item[] {
	return groups.flatMap((group) =>
		group.lines.map((line) => cartItemToGA4(line, group.store?.name)),
	);
}

export function sumValue(
	items: { price?: number; quantity?: number }[],
): number {
	return items.reduce(
		(total, it) => total + (it.price ?? 0) * (it.quantity ?? 1),
		0,
	);
}
