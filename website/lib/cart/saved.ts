import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";

const SAVED_STORAGE_KEY = LOCAL_PRIVATE_KEYS.savedItems.key;

export interface SavedCartItem {
	id: string;
	skuId: string;
	productId?: string | number;
	name: string;
	price?: string;
	quantity: number;
	image?: string;
	unit?: string;
	sellerName?: string;
	sellerStoreId?: string;
	sellerLogoUrl?: string;
	href?: string;
}

function isBrowser() {
	return typeof window !== "undefined" && typeof localStorage !== "undefined";
}

function read(): SavedCartItem[] {
	if (!isBrowser()) return [];
	try {
		const parsed = JSON.parse(localStorage.getItem(SAVED_STORAGE_KEY) || "[]");
		if (!Array.isArray(parsed)) return [];
		return parsed.map((value: Record<string, unknown>) => {
			const id = String(value.id ?? value.skuId ?? "");
			const price = String(value.price ?? "");
			return {
				id,
				skuId: String(value.skuId ?? id),
				productId: value.productId as string | number | undefined,
				name: String(value.name ?? ""),
				price: /^\d+$/.test(price) ? price : undefined,
				quantity: Number(value.quantity ?? 1),
				image: value.image as string | undefined,
				unit: value.unit as string | undefined,
				sellerName: value.sellerName as string | undefined,
				sellerStoreId: value.sellerStoreId as string | undefined,
				sellerLogoUrl: value.sellerLogoUrl as string | undefined,
				href: value.href as string | undefined,
			};
		});
	} catch {
		return [];
	}
}

function write(items: SavedCartItem[]) {
	if (!isBrowser()) return;
	localStorage.setItem(SAVED_STORAGE_KEY, JSON.stringify(items));
}

export function getSavedItems(): SavedCartItem[] {
	return read();
}

export function saveItem(item: SavedCartItem): SavedCartItem[] {
	const items = read();
	if (!items.find((it) => it.id === item.id)) {
		items.push({ ...item, quantity: Math.max(1, item.quantity) });
	}
	write(items);
	return items;
}

export function removeSavedItem(id: string): SavedCartItem[] {
	const items = read().filter((it) => it.id !== id);
	write(items);
	return items;
}
