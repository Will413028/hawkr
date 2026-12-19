import { timestampDate } from "@bufbuild/protobuf/wkt";
import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { StoreCard } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { buyerAppClient } from "../connect/buyer";
import { imageUri } from "../media/image";
import { minorUnitsOrZero } from "../money/minor-units";

export interface HistoryItem {
	id: string;
	productId: string;
	productName: string;

	imageKey?: string;
	imageUrl?: string;
	minPrice: string;
	maxPrice: string;
	rating: string;
	sellerId: string;
	sellerName: string;

	storeCode?: string;

	logoUrl?: string;

	store?: StoreCard;
	visitedAt: string;

	available?: boolean;
}

export async function fetchHistory({
	pageToken = "",
	size = 30,
}: {
	pageToken?: string;
	size?: number;
} = {}): Promise<{ items: HistoryItem[]; nextPageToken: string }> {
	const response = await buyerAppClient().listVisits({
		pageSize: size,
		pageToken,
	});
	return {
		items: response.visits.map((visit) => {
			const product = visit.product;
			const store = product?.store;
			return {
				id: product?.id ?? "",
				productId: product?.id ?? "",
				productName: product?.name ?? "",
				imageKey: imageUri(product?.image, "card"),
				imageUrl: imageUri(product?.image, "card"),
				minPrice: String(minorUnitsOrZero(product?.minPrice)),
				maxPrice: String(minorUnitsOrZero(product?.maxPrice)),
				rating: String(product?.rating ?? ""),
				sellerId: product?.storeId ?? "",
				sellerName: store?.name ?? "",
				storeCode: store?.storeCode,
				logoUrl: imageUri(store?.logo, "avatar"),
				store,
				visitedAt: visit.visitTime
					? timestampDate(visit.visitTime).toISOString()
					: "",
				available: product?.availability === ProductAvailability.IN_STOCK,
			};
		}),
		nextPageToken: response.nextPageToken,
	};
}

export async function pushHistory(productId: string): Promise<void> {
	await buyerAppClient().recordVisit({ productId });
}

export async function clearHistory(): Promise<void> {
	await buyerAppClient().clearVisits({});
}
