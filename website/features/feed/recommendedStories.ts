import type { StoryItem } from "@/features/feed/components/StoryRail";
import type { RecommendedStore } from "@/lib/discovery/recommended";
import { storeLocation } from "@/lib/seller/store-location";

const RAIL_SIZE = 12;

export function recommendedStoriesFromStores(
	stores: readonly RecommendedStore[],
): StoryItem[] {
	return stores.slice(0, RAIL_SIZE).map((store) => {
		const location = storeLocation(store.townCode);
		return {
			id: store.id,
			storeCode: store.storeCode,
			name: store.name,
			avatar: store.logoUrl,
			city: location?.city,
			district: location?.district,
		} satisfies StoryItem;
	});
}
