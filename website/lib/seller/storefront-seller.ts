import { getCachedStore } from "@/lib/api/cached";
import type { PublicStoreView } from "./public-store";

export type StorefrontSeller = Partial<PublicStoreView>;

export interface ResolvedStorefront {
	seller: StorefrontSeller;

	storeId: string;
}

export async function resolveStorefront(
	routeId: string,
): Promise<ResolvedStorefront | null> {
	const store = await getCachedStore(routeId);
	return store ? { seller: store, storeId: store.storeId } : null;
}
