import type { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";

export const ACCOUNT_TYPE = {
	BUYER: 1,
	SELLER: 2,
	BOTH: 3,
	ADMIN: 4,
} as const;

export type AccountTypeValue = (typeof ACCOUNT_TYPE)[keyof typeof ACCOUNT_TYPE];

export type Role = "guest" | "buyer" | "seller" | "admin";

export function roleFromAccountType(t?: number | null): Role {
	if (t === ACCOUNT_TYPE.ADMIN) return "admin";
	if (t === ACCOUNT_TYPE.SELLER) return "seller";
	if (t === ACCOUNT_TYPE.BUYER) return "buyer";
	if (t === ACCOUNT_TYPE.BOTH) return "seller";
	return "guest";
}

export interface PostProductData {
	id: string;

	imageKey: string;
	name: string;
	price: string;
}

export interface PostViewerActor {
	kind: "buyer" | "store";
	id: string;

	name?: string;
	avatarKey?: string;
}

export interface PostViewerState {
	canComment: boolean;
	actor?: PostViewerActor;
}

export interface PostListItem {
	etag?: string;
	id: string;
	sellerId: string;

	storeCode: string;
	sellerName: string;

	logoKey: string;
	content: string;

	imageKeys: string[];
	tags: string[];
	product?: PostProductData | null;
	commentCount: number;
	likeCount: number;
	shareCount: number;
	viewCount: number;
	isLiked: boolean;
	createdAt: number;
	hiddenAt?: number;
	hiddenReason?: string;

	takedownMeasureId?: string;

	viewer?: PostViewerState;

	publishStatus?: PostStatus;

	scheduledPublishAt?: string;

	updatedAt?: number;
}

export interface PostDetail {
	id: string;
	sellerId: string;
	sellerName: string;

	logoKey: string;
	content: string;

	imageKeys: string[];
	tags: string[];
	products: PostProductData[];
	commentCount: number;
	likeCount: number;
	shareCount: number;
	viewCount: number;
	isLiked: boolean;
	createdAt: number;

	viewer?: PostViewerState;
}

export interface MyPostDetail extends PostDetail {
	etag?: string;
	publishStatus?: PostStatus;
	scheduledPublishAt?: string;
	hiddenAt?: number;
	hiddenReason?: string;
	takedownMeasureId?: string;
}

export interface BuyerInfo {
	uid: string;
	buyerName: string;
	avatarUrl: string;
	phone: string;
}

export interface ApiEnvelope<T> {
	code: number;
	data: T;
	message?: string;
}

export interface Paginated<T> {
	page: string | number;
	pageSize: string | number;
	total: string | number;
	records: T[];
}
