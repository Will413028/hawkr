import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";
import type { ListTotal } from "@/lib/catalog/public";
import type { MarketProductItem } from "./types";

export const MARKET_LIST_SNAPSHOT_VERSION = 3;

export interface MarketListSnapshot {
	version: typeof MARKET_LIST_SNAPSHOT_VERSION;
	key: string;
	products: MarketProductItem[];
	nextPageToken: string;
	originToken: string;
	scrollY: number;
	total?: ListTotal;

	savedAt?: number;
}

const STORAGE_KEY = LOCAL_PRIVATE_KEYS.marketListSnapshot.key;

const RESTORE_WINDOW_MS = 5 * 60 * 1000;

function readStoredMarketListSnapshot(key: string): MarketListSnapshot | null {
	try {
		const raw = window.sessionStorage.getItem(STORAGE_KEY);
		if (!raw) return null;
		const snapshot = JSON.parse(raw) as MarketListSnapshot;
		if (snapshot.version !== MARKET_LIST_SNAPSHOT_VERSION) return null;
		if (snapshot.key !== key) return null;
		if (typeof snapshot.nextPageToken !== "string") return null;
		if (typeof snapshot.originToken !== "string") return null;
		if (Date.now() - (snapshot.savedAt ?? 0) > RESTORE_WINDOW_MS) return null;
		if (!Array.isArray(snapshot.products) || snapshot.products.length === 0) {
			return null;
		}
		return snapshot;
	} catch {
		return null;
	}
}

export function saveMarketListSnapshot(snapshot: MarketListSnapshot): void {
	try {
		window.sessionStorage.setItem(
			STORAGE_KEY,
			JSON.stringify({ ...snapshot, savedAt: Date.now() }),
		);
	} catch {}
}

export function peekMarketListSnapshot(key: string): MarketListSnapshot | null {
	return readStoredMarketListSnapshot(key);
}

export function marketListSnapshotForInitialRender(
	hydrationSafeClientRender: boolean,
	readSnapshot: () => MarketListSnapshot | null,
): MarketListSnapshot | null {
	return hydrationSafeClientRender ? readSnapshot() : null;
}

export function takeMarketListSnapshot(key: string): MarketListSnapshot | null {
	const snapshot = readStoredMarketListSnapshot(key);
	try {
		window.sessionStorage.removeItem(STORAGE_KEY);
	} catch {}
	return snapshot;
}
