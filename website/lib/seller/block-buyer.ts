import { timestampDate } from "@bufbuild/protobuf/wkt";
import { sellerAppClient } from "../connect/seller";
import { imageUri } from "../media/image";

type SellerClient = ReturnType<typeof sellerAppClient>;

export async function blockBuyerByComment(
	commentId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<{ changed: boolean }> {
	const res = await client().blockBuyer({
		source: { case: "commentId", value: commentId },
	});
	return { changed: res.changed };
}

export async function blockBuyerByForumEntry(
	forumEntryId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<{ changed: boolean }> {
	const res = await client().blockBuyer({
		source: { case: "forumEntryId", value: forumEntryId },
	});
	return { changed: res.changed };
}

export const BLOCKED_BUYERS_PAGE_SIZE = 20;

export interface BlockedBuyerItem {
	buyerId: string;

	deleted: boolean;
	name: string;
	avatarUrl?: string;

	blockedAt?: string;
}

export interface BlockedBuyersPage {
	items: BlockedBuyerItem[];
	nextPageToken: string;
}

export async function listBlockedBuyers(
	pageToken = "",
	client: () => SellerClient = sellerAppClient,
): Promise<BlockedBuyersPage> {
	const res = await client().listBlockedBuyers({
		pageSize: BLOCKED_BUYERS_PAGE_SIZE,
		pageToken,
	});
	return {
		items: res.blockedBuyers.flatMap((blocked) =>
			blocked.buyer?.id
				? [
						{
							buyerId: blocked.buyer.id,
							deleted: blocked.buyer.deleted,
							name: blocked.buyer.displayName,
							avatarUrl: imageUri(blocked.buyer.avatar, "avatar"),
							blockedAt: blocked.createTime
								? timestampDate(blocked.createTime).toISOString()
								: undefined,
						},
					]
				: [],
		),
		nextPageToken: res.nextPageToken,
	};
}

export async function unblockBuyer(
	buyerId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<{ changed: boolean }> {
	const res = await client().unblockBuyer({ buyerId });
	return { changed: res.changed };
}
