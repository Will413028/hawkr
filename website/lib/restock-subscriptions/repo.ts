import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { RestockSubscription } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { buyerAppClient } from "../connect/buyer";
import { imageUri } from "../media/image";

export async function subscribeRestock(
	productId: number | string,
	skuId: number | string,
): Promise<void> {
	await buyerAppClient().subscribeRestock({
		productId: String(productId),
		skuId: String(skuId),
	});
}

export async function unsubscribeRestock(
	skuId: number | string,
): Promise<void> {
	await buyerAppClient().unsubscribeRestock({ skuId: String(skuId) });
}

export interface RestockSubscriptionItem {
	subscriptionId: string;
	productId: string;
	skuId: string;
	productName: string;
	productImage: string;
	productStatus: string;
	createdAt: string;

	available: boolean;
}

export function restockFromConnect(
	row: RestockSubscription,
): RestockSubscriptionItem {
	return {
		subscriptionId: row.skuId,
		productId: row.product?.id ?? "",
		skuId: row.skuId,
		productName: row.product?.name ?? "",
		productImage: imageUri(row.product?.image, "card") ?? "",
		productStatus: "",
		createdAt: row.createTime
			? timestampDate(row.createTime).toISOString()
			: "",
		available: row.product?.availability === ProductAvailability.IN_STOCK,
	};
}

export interface RestockListPage {
	records: RestockSubscriptionItem[];
	hasMore: boolean;
	nextCursorId: string;
}

export async function fetchRestockSubscriptions(
	opts: { cursorId?: string; pageSize?: number } = {},
): Promise<RestockListPage> {
	const page = await buyerAppClient().listRestockSubscriptions({
		pageToken: opts.cursorId ?? "",
		pageSize: opts.pageSize ?? 20,
	});
	const records = page.restockSubscriptions.map(restockFromConnect);
	return {
		records,
		hasMore: Boolean(page.nextPageToken),
		nextCursorId: page.nextPageToken,
	};
}
