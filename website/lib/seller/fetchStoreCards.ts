import type { StoreCard } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { sellerPublicClient } from "@/lib/connect/seller-public";
import type { PublicTransportOptions } from "@/lib/connect/transport";

const BATCH_LIMIT = 100;

export function normalizeStoreIds(ids: readonly string[]): string[] {
	return [...new Set(ids.map((id) => id.trim()).filter(Boolean))].sort();
}

export async function fetchStoreCards(
	ids: readonly string[],
	opts: PublicTransportOptions & { signal?: AbortSignal } = {},
): Promise<Map<string, StoreCard>> {
	const { signal, ...transport } = opts;
	const unique = normalizeStoreIds(ids);
	const client = sellerPublicClient(transport);
	const out = new Map<string, StoreCard>();
	for (let i = 0; i < unique.length; i += BATCH_LIMIT) {
		const res = await client.batchGetStores(
			{ ids: unique.slice(i, i + BATCH_LIMIT) },
			{ signal },
		);
		for (const card of res.stores) out.set(card.id, card);
	}
	return out;
}
