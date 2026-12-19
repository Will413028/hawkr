import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { Review as WireReview } from "@hawkr/api/gen/hawkr/review/v1alpha1/review_pb";
import { reviewAppClient, reviewPublicClient } from "../connect/review";
import type { PublicTransportOptions } from "../connect/transport";
import { imageUri } from "../media/image";
import { minorNumber } from "../money/minor-units";

export interface ReviewReply {
	content: string;

	repliedAt: string;
}

export interface Review {
	id: string;
	productId: string;
	storeId: string;

	username?: string;
	avatarUrl?: string;
	rating: number;
	content: string;
	imageUrls: string[];

	skuName: string;
	productImageUrl?: string;

	price: number;
	reply?: ReviewReply;

	createdAt: number;
	orderNo?: string;
	orderItemId?: string;

	isMine: boolean;
}

export interface ReviewStats {
	totalCount: number;
	averageRating: number;
	rating1Count: number;
	rating2Count: number;
	rating3Count: number;
	rating4Count: number;
	rating5Count: number;
}

export interface ReviewPage {
	reviews: Review[];

	nextPageToken: string;
}

export interface ReadOptions extends PublicTransportOptions {
	signal?: AbortSignal;
	timeoutMs?: number;
}

export const REVIEW_PHOTO_LIMIT = 4;

function secondsOf(ts: Parameters<typeof timestampDate>[0]): number {
	return timestampDate(ts).getTime();
}

export function reviewFromWire(wire: WireReview): Review {
	return {
		id: wire.id,
		productId: wire.productId,
		storeId: wire.storeId,
		username: wire.author?.name?.trim() || undefined,
		avatarUrl: imageUri(wire.author?.avatar, "avatar"),
		rating: wire.rating,
		content: wire.content,
		imageUrls: wire.images.flatMap((img) => {
			const url = imageUri(img, "card");
			return url ? [url] : [];
		}),
		skuName: wire.skuName,
		productImageUrl: imageUri(wire.itemImage, "thumb"),
		price: minorNumber(wire.price),
		reply: wire.reply
			? {
					content: wire.reply.content,
					repliedAt: wire.reply.replyTime
						? timestampDate(wire.reply.replyTime).toISOString()
						: "",
				}
			: undefined,
		createdAt: wire.createTime ? secondsOf(wire.createTime) : 0,
		orderNo: wire.orderNo || undefined,
		orderItemId: wire.orderItemId || undefined,
		isMine: wire.isMine,
	};
}

interface WireStats {
	count: number;
	average: number;
	distribution: readonly { rating: number; count: number }[];
}

export function statsFromWire(wire: WireStats): ReviewStats {
	const at = (star: number) =>
		wire.distribution.find((d) => d.rating === star)?.count ?? 0;
	return {
		totalCount: wire.count,
		averageRating: wire.average,
		rating1Count: at(1),
		rating2Count: at(2),
		rating3Count: at(3),
		rating4Count: at(4),
		rating5Count: at(5),
	};
}

function splitOptions(opts: ReadOptions) {
	const { signal, timeoutMs, ...transport } = opts;
	return { transport, call: { signal, timeoutMs } };
}

export const PRODUCT_REVIEWS_PAGE_SIZE = 10;

export async function fetchProductReviewsPage(
	productId: string,
	{
		pageToken = "",
		pageSize = PRODUCT_REVIEWS_PAGE_SIZE,
		rating,
		withImages = false,
		...opts
	}: {
		pageToken?: string;
		pageSize?: number;

		rating?: number;
		withImages?: boolean;
	} & ReadOptions = {},
): Promise<ReviewPage> {
	const { transport, call } = splitOptions(opts);
	const res = await reviewPublicClient(transport).listProductReviews(
		{ productId, pageSize, pageToken, rating, withImages },
		call,
	);
	return {
		reviews: res.reviews.map(reviewFromWire),
		nextPageToken: res.nextPageToken,
	};
}

export async function fetchProductReviewStats(
	productId: string,
	opts: ReadOptions = {},
): Promise<ReviewStats> {
	const { transport, call } = splitOptions(opts);
	return statsFromWire(
		await reviewPublicClient(transport).getProductReviewStats(
			{ productId },
			call,
		),
	);
}

export const STORE_REVIEWS_PAGE_SIZE = 10;

export async function fetchStoreReviewsPage(
	storeId: string,
	{
		pageToken = "",
		pageSize = STORE_REVIEWS_PAGE_SIZE,
		...opts
	}: { pageToken?: string; pageSize?: number } & ReadOptions = {},
): Promise<ReviewPage> {
	const { transport, call } = splitOptions(opts);
	const res = await reviewPublicClient(transport).listStoreReviews(
		{ storeId, pageSize, pageToken },
		call,
	);
	return {
		reviews: res.reviews.map(reviewFromWire),
		nextPageToken: res.nextPageToken,
	};
}

export async function fetchStoreReviewStats(
	storeId: string,
	opts: ReadOptions = {},
): Promise<ReviewStats> {
	const { transport, call } = splitOptions(opts);
	return statsFromWire(
		await reviewPublicClient(transport).getStoreReviewStats({ storeId }, call),
	);
}

export async function fetchStoreReviewsAtPage(
	storeId: string,
	page: number,
	opts: ReadOptions = {},
): Promise<ReviewPage> {
	let token = "";
	for (let current = 1; current < page; current++) {
		const skipped = await fetchStoreReviewsPage(storeId, {
			...opts,
			pageToken: token,
		});
		if (skipped.nextPageToken === "") return { reviews: [], nextPageToken: "" };
		token = skipped.nextPageToken;
	}
	return fetchStoreReviewsPage(storeId, { ...opts, pageToken: token });
}

export const MY_REVIEWS_PAGE_SIZE = 20;

export async function fetchMyReviewsPage({
	pageToken = "",
	pageSize = MY_REVIEWS_PAGE_SIZE,
	signal,
}: {
	pageToken?: string;
	pageSize?: number;
	signal?: AbortSignal;
} = {}): Promise<ReviewPage> {
	const res = await reviewAppClient().listMyReviews(
		{ pageSize, pageToken },
		{ signal },
	);
	return {
		reviews: res.reviews.map(reviewFromWire),
		nextPageToken: res.nextPageToken,
	};
}

export interface SubmitOrderItemReviewBody {
	orderNo: string;
	orderItemId: string;
	rating: number;
	content?: string;

	stagedTokens?: string[];
}

export async function submitOrderItemReview(
	body: SubmitOrderItemReviewBody,
): Promise<Review> {
	const res = await reviewAppClient().createReview({
		orderNo: body.orderNo,
		orderItemId: body.orderItemId,
		rating: body.rating,
		content: body.content ?? "",
		imageStagedTokens: body.stagedTokens ?? [],
	});
	if (!res.review) throw new Error("CreateReview returned no review");
	return reviewFromWire(res.review);
}

export async function replyReview(
	reviewId: string,
	content: string,
): Promise<Review> {
	const res = await reviewAppClient().replyReview({ reviewId, content });
	if (!res.review) throw new Error("ReplyReview returned no review");
	return reviewFromWire(res.review);
}
