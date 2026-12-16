import { StoreCardStatus } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { discoveryPublicClient } from "@/lib/connect/discovery";
import type { PublicTransportOptions } from "@/lib/connect/transport";
import { imageUri } from "@/lib/media/image";

export interface RecommendedStore {
	id: string;
	storeCode: string;
	name: string;
	logoUrl: string;
	coverUrl: string;
	regionCode: string;
	locality: string;
	ratingAverage?: number;
	reviewCount?: number;
	followerCount?: number;
}

export interface HomeMerchantItem {
	id: string;
	name: string;
	location: string;
	image: string;
	logo_url: string;
	rating?: number;
	reviewCount?: number;
	followers?: number;
	href: string;
}

export interface FetchRecommendedStoresOptions extends PublicTransportOptions {
	signal?: AbortSignal;
}

export async function fetchRecommendedStores(
	limit: number,
	opts: FetchRecommendedStoresOptions = {},
): Promise<RecommendedStore[]> {
	const { signal, ...transport } = opts;
	const res = await discoveryPublicClient(transport).suggestRecommendedSellers(
		{ maxResults: limit },
		{ signal },
	);
	const out: RecommendedStore[] = [];
	for (const seller of res.sellers) {
		const card = seller.store;
		const name = card?.name?.trim() ?? "";
		if (
			!card ||
			card.status !== StoreCardStatus.OPEN ||
			!card.id ||
			!card.storeCode ||
			!name
		) {
			continue;
		}
		out.push({
			id: card.id,
			storeCode: card.storeCode,
			name,
			logoUrl: imageUri(card.logo, "avatar") ?? "",
			coverUrl: imageUri(card.coverImage, "card") ?? "",
			regionCode: card.regionCode,
			locality: card.locality,
			...(card.ratingAverage !== undefined
				? { ratingAverage: card.ratingAverage }
				: {}),
			...(card.reviewCount !== undefined
				? { reviewCount: card.reviewCount }
				: {}),
			...(seller.followerCount !== undefined
				? { followerCount: seller.followerCount }
				: {}),
		});
	}
	return out;
}
