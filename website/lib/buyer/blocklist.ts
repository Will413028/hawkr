import type {
	BlockedBuyer,
	BlockedStore,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { buyerAppClient } from "../connect/buyer";

type BuyerClient = ReturnType<typeof buyerAppClient>;

export const BLOCKLIST_PAGE_SIZE = 20;

export interface BlockedPage<T> {
	items: T[];
	nextPageToken: string;
}

export async function listBlockedStores(
	pageToken = "",
	client: () => BuyerClient = buyerAppClient,
): Promise<BlockedPage<BlockedStore>> {
	const res = await client().listBlockedStores({
		pageSize: BLOCKLIST_PAGE_SIZE,
		pageToken,
	});
	return {
		items: res.blockedStores.filter((s) => s.storeId !== ""),
		nextPageToken: res.nextPageToken,
	};
}

export async function listBlockedBuyers(
	pageToken = "",
	client: () => BuyerClient = buyerAppClient,
): Promise<BlockedPage<BlockedBuyer>> {
	const res = await client().listBlockedBuyers({
		pageSize: BLOCKLIST_PAGE_SIZE,
		pageToken,
	});
	return {
		items: res.blockedBuyers.filter((b) => b.buyerId !== ""),
		nextPageToken: res.nextPageToken,
	};
}

export async function unblockStore(
	storeId: string,
	client: () => BuyerClient = buyerAppClient,
): Promise<void> {
	await client().unblockStore({ storeId });
}

export async function unblockBuyer(
	buyerId: string,
	client: () => BuyerClient = buyerAppClient,
): Promise<void> {
	await client().unblockBuyer({ buyerId });
}
