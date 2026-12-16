import { Code, ConnectError } from "@connectrpc/connect";
import { townByCode } from "@hawkr/twaddr/lookup";
import { sellerPublicClient } from "@/lib/connect/seller-public";
import type { PublicTransportOptions } from "@/lib/connect/transport";
import { imageUri } from "@/lib/media/image";

export interface PublicStoreView {
	storeId: string;
	storeCode: string;
	name: string;
	description: string;
	prize: string;
	websiteUrl: string;
	logo_url: string;
	coverImage: string;

	city: string;
	district: string;
	followerCount?: number;
	reviewCount?: number;
	ratingAverage?: number;
}

export function isStoreCodeShape(segment: string): boolean {
	return /^[1-9]\d{0,9}$/.test(segment);
}

export function isStoreAbsentError(err: unknown): boolean {
	return ConnectError.from(err).code === Code.NotFound;
}

export async function fetchPublicStore(
	storeCode: string,
	opts: PublicTransportOptions & {
		signal?: AbortSignal;
		timeoutMs?: number;
	} = {},
): Promise<PublicStoreView | null> {
	const { signal, timeoutMs, ...transport } = opts;
	if (!isStoreCodeShape(storeCode)) return null;
	let res: Awaited<
		ReturnType<ReturnType<typeof sellerPublicClient>["getStore"]>
	>;
	try {
		res = await sellerPublicClient(transport).getStore(
			{ storeCode },
			{ signal, timeoutMs },
		);
	} catch (err) {
		if (isStoreAbsentError(err)) return null;
		throw err;
	}
	const store = res.store;
	if (!store?.id) throw new Error("GetStore returned a store without id");
	return storeViewOf(
		{
			id: store.id,
			storeCode: store.storeCode,
			storeName: store.storeName,
			description: store.description,
			prize: store.prize,
			websiteUrl: store.websiteUrl,
			logo: store.logo,
			coverImage: store.coverImage,
			regionCode: store.regionCode,
			locality: store.locality,
		},
		res.stats,
	);
}

export interface StoreViewFields {
	id: string;
	storeCode: string;
	storeName: string;
	description: string;
	prize: string;
	websiteUrl: string;
	logo: Parameters<typeof imageUri>[0];
	coverImage: Parameters<typeof imageUri>[0];
	regionCode: string;
	locality: string;
}

export function storeViewOf(
	store: StoreViewFields,
	stats:
		| {
				followerCount?: number;
				reviewCount?: number;
				ratingAverage?: number;
		  }
		| undefined,
): PublicStoreView {
	const town =
		store.regionCode === "TW" && store.locality
			? townByCode(store.locality)
			: undefined;
	return {
		storeId: store.id,
		storeCode: store.storeCode,
		name: store.storeName,
		description: store.description,
		prize: store.prize,
		websiteUrl: store.websiteUrl,
		logo_url: imageUri(store.logo, "avatar") ?? "",
		coverImage: imageUri(store.coverImage, "banner") ?? "",
		city: town?.countyName ?? "",
		district: town?.name ?? "",
		...(stats?.followerCount !== undefined
			? { followerCount: stats.followerCount }
			: {}),
		...(stats?.reviewCount !== undefined
			? { reviewCount: stats.reviewCount }
			: {}),
		...(stats?.ratingAverage !== undefined
			? { ratingAverage: stats.ratingAverage }
			: {}),
	};
}
