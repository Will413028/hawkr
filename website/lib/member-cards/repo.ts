import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { StoreCard } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { buyerAppClient } from "../connect/buyer";
import { imageUri } from "../media/image";
import { minorNumber } from "../money/minor-units";

export interface MemberCard {
	sellerId: string;
	sellerName: string;
	sellerLogo: string;
	coverUrl: string;

	storeCode: string;

	store?: StoreCard;

	totalSpending: string;
	isVip: boolean;
}

export interface SpendingRecord {
	orderDate: string;
	orderSn: string;
	amount: string;
	refund: string;
	hasCoupon: boolean;
}

export interface SpendingRecordsResult {
	records: SpendingRecord[];
	totalSpending: string;
	totalRefund: string;
	nextPageToken: string;
}

export function normalizeMemberCard(input: unknown): MemberCard {
	const raw = (input ?? {}) as Record<string, unknown>;
	return {
		sellerId: String(raw.sellerId ?? ""),
		sellerName: String(raw.sellerName ?? ""),
		sellerLogo: typeof raw.logoUrl === "string" ? raw.logoUrl.trim() : "",
		coverUrl: String(raw.coverKey ?? ""),
		storeCode: String(raw.storeCode ?? ""),
		totalSpending: String(raw.totalSpending ?? "0"),
		isVip: Boolean(raw.isVip ?? false),
	};
}

export async function fetchMemberCards({
	pageToken = "",
	size = 20,
}: {
	pageToken?: string;
	size?: number;
} = {}): Promise<{
	records: MemberCard[];
	nextPageToken: string;
}> {
	const result = await buyerAppClient().listMemberCards({
		pageSize: size,
		pageToken,
	});
	return {
		records: result.memberCards.map((card) => ({
			sellerId: card.storeId,
			sellerName: card.store?.name ?? "",
			sellerLogo: imageUri(card.store?.logo, "avatar") ?? "",
			coverUrl: imageUri(card.store?.coverImage, "card") ?? "",
			storeCode: card.store?.storeCode ?? "",
			store: card.store,
			totalSpending: String(minorNumber(card.totalSpent)),
			isVip: card.vip,
		})),
		nextPageToken: result.nextPageToken,
	};
}

export async function fetchSpendingRecords({
	sellerId,
	pageToken = "",
	size = 20,
}: {
	sellerId: string;
	pageToken?: string;
	size?: number;
}): Promise<SpendingRecordsResult> {
	const result = await buyerAppClient().listSpendingRecords({
		storeId: sellerId,
		pageSize: size,
		pageToken,
	});
	return {
		records: result.records.map((record) => ({
			orderDate: record.orderTime
				? timestampDate(record.orderTime).toISOString()
				: "",
			orderSn: record.orderNumber,
			amount: String(minorNumber(record.amount)),
			refund: String(minorNumber(record.refundedAmount)),
			hasCoupon: record.couponApplied,
		})),
		totalSpending: String(minorNumber(result.totalSpent)),
		totalRefund: String(minorNumber(result.totalRefunded)),
		nextPageToken: result.nextPageToken,
	};
}
