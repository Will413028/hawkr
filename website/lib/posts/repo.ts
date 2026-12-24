import {
	ActorKind,
	type Post,
} from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { imageUri } from "@/lib/media/image";
import { placeholders } from "@/lib/media/public-assets";
import { minorNumber } from "@/lib/money/minor-units";
import { formatPriceRange } from "@/lib/products/pricing";
import type {
	PostDetail,
	PostListItem,
	PostProductData,
	PostViewerActor,
	PostViewerState,
} from "../api/openapi-types";
import {
	socialAppClient,
	socialPublicClient,
	socialViewerClient,
} from "../connect/social";
import type { PublicTransportOptions } from "../connect/transport";
import { normalizePostTag, uniquePostTags } from "./tags";

export const FALLBACK_POST_IMAGE = placeholders.post;

export interface PostsPage {
	records: PostListItem[];

	nextPageToken: string;
	pageSize: number;
}

const toSeconds = (t: { seconds: bigint } | undefined): number =>
	t ? Number(t.seconds) : 0;

export function postProductOf(post: Post): PostProductData | null {
	const product = post.product;
	if (!product) return null;
	return {
		id: product.id,
		imageKey: imageUri(product.image, "thumb") ?? "",
		name: product.name,
		price: formatPriceRange(
			minorNumber(product.minPrice),
			minorNumber(product.maxPrice),
		),
	};
}

function viewerActorOf(post: Post): PostViewerActor | undefined {
	const actor = post.viewerActor;
	if (!actor) return undefined;
	const kind =
		actor.kind === ActorKind.STORE
			? "store"
			: actor.kind === ActorKind.BUYER
				? "buyer"
				: undefined;
	if (!kind) return undefined;
	const avatarKey = imageUri(actor.avatar, "avatar");
	return {
		kind,
		id: actor.id,
		...(actor.name?.trim() ? { name: actor.name.trim() } : {}),
		...(avatarKey ? { avatarKey } : {}),
	};
}

export function postViewerOf(post: Post): PostViewerState | undefined {
	if (!viewerKnown(post)) return undefined;
	return viewerStateOf(post);
}

function viewerKnown(post: Post): boolean {
	return Boolean(viewerActorOf(post) || post.viewerCanComment);
}

function viewerStateOf(post: Post): PostViewerState {
	const actor = viewerActorOf(post);
	return { canComment: post.viewerCanComment, ...(actor ? { actor } : {}) };
}

function viewerField(post: Post): { viewer?: PostViewerState } {
	const viewer = postViewerOf(post);
	return viewer ? { viewer } : {};
}

export function postToListItem(post: Post): PostListItem {
	const image = imageUri(post.image, "card");
	const store = post.store;
	return {
		id: post.id,
		sellerId: store?.id ?? "",
		storeCode: store?.storeCode ?? "",
		sellerName: store?.name?.trim() || "Hawkr 選品",
		logoKey: imageUri(store?.logo, "avatar") ?? "",
		content: post.body,
		imageKeys: [image?.trim() || FALLBACK_POST_IMAGE],
		tags: uniquePostTags(post.hashtags.map((h) => h.display || h.name)),
		product: postProductOf(post),
		commentCount: Number(post.commentCount),
		likeCount: Number(post.likeCount),
		shareCount: Number(post.shareCount),
		viewCount: Number(post.viewCount),
		isLiked: post.viewerLiked,
		createdAt: toSeconds(post.publishTime ?? post.createTime),
		...(post.etag ? { etag: post.etag } : {}),
		...viewerField(post),
	};
}

export function postToDetail(post: Post): PostDetail & { productId?: string } {
	const product = postProductOf(post);
	const image = imageUri(post.image, "detail");
	const store = post.store;
	return {
		id: post.id,
		sellerId: store?.id ?? "",
		sellerName: store?.name?.trim() || "Hawkr 選品",
		logoKey: imageUri(store?.logo, "avatar") ?? "",
		content: post.body,
		imageKeys: image ? [image] : [],
		tags: uniquePostTags(post.hashtags.map((h) => h.display || h.name)),
		products: product ? [product] : [],
		...(post.productId ? { productId: post.productId } : {}),
		commentCount: Number(post.commentCount),
		likeCount: Number(post.likeCount),
		shareCount: Number(post.shareCount),
		viewCount: Number(post.viewCount),
		isLiked: post.viewerLiked,
		createdAt: toSeconds(post.publishTime ?? post.createTime),
		...viewerField(post),
	};
}

export interface FetchPostsPageOptions extends PublicTransportOptions {
	pageToken?: string;
	pageSize?: number;

	storeId?: string;
	tag?: string;
	signal?: AbortSignal;

	viewer?: boolean;

	strict?: boolean;
}

export async function fetchPostsPage({
	pageToken = "",
	pageSize = 12,
	storeId,
	tag,
	signal,
	viewer = false,
	strict = false,
	...transport
}: FetchPostsPageOptions = {}): Promise<PostsPage> {
	const hashtag = normalizePostTag(tag);
	if (storeId && hashtag) {
		throw new Error("fetchPostsPage: storeId and tag cannot both be set");
	}
	const client = viewer
		? socialViewerClient(transport)
		: socialPublicClient(transport);
	try {
		const res = await client.listPosts(
			{
				pageSize,
				pageToken,
				...(storeId ? { storeId } : {}),
				...(hashtag ? { hashtag } : {}),
			},
			{ signal },
		);
		return {
			records: res.posts.map(postToListItem),
			nextPageToken: res.nextPageToken,
			pageSize,
		};
	} catch (error) {
		if (strict) throw error;
		return { records: [], nextPageToken: "", pageSize };
	}
}

export async function fetchPostDetailForViewer(
	postId: string,
	signal?: AbortSignal,
): Promise<PostDetail> {
	const res = await socialViewerClient().getPost({ postId }, { signal });
	if (!res.post) throw new Error("post missing");
	return postToDetail(res.post);
}

export async function fetchPostViewerState(
	postId: string,
	signal?: AbortSignal,
): Promise<PostViewerState> {
	const res = await socialViewerClient().getPost({ postId }, { signal });
	if (!res.post) throw new Error("post missing");
	return viewerStateOf(res.post);
}

export async function fetchTrendingPosts(
	count = 5,
	opts: PublicTransportOptions & {
		signal?: AbortSignal;

		strict?: boolean;
	} = {},
): Promise<PostListItem[]> {
	const { signal, strict = false, ...transport } = opts;
	try {
		const res = await socialPublicClient(transport).suggestTrendingPosts(
			{ maxResults: count },
			{ signal },
		);
		return res.posts.map(postToListItem);
	} catch (error) {
		if (strict) throw error;
		return [];
	}
}

export async function recordPostView(postId: string): Promise<void> {
	try {
		await socialViewerClient().recordPostView({ postId });
	} catch {}
}

export async function setPostLiked(
	postId: string,
	liked: boolean,
): Promise<{ liked: boolean }> {
	const client = socialAppClient();
	if (liked) await client.likePost({ postId });
	else await client.unlikePost({ postId });
	return { liked };
}

export async function sharePost(postId: string): Promise<void> {
	await socialAppClient().sharePost({ postId });
}

export interface PostTagSuggestion {
	name: string;
	postCount: number;
}

export interface TrendingPostTag {
	name: string;
	label: string;
	count: number;
}

export async function suggestPostTags({
	q,
	mode = "prefix",
	limit = 10,
	signal,
}: {
	q: string;
	mode?: "prefix" | "contain";
	limit?: number;
	signal?: AbortSignal;
}): Promise<PostTagSuggestion[]> {
	const query = normalizePostTag(q);
	if (!query) return [];
	try {
		const res = await socialPublicClient().suggestTags(
			{
				query,
				contains: mode === "contain",
				maxResults: Math.min(Math.max(limit, 1), 20),
			},
			{ signal },
		);
		return res.tags.flatMap((tag) => {
			const name = normalizePostTag(tag.name);
			return name ? [{ name, postCount: Number(tag.postCount) }] : [];
		});
	} catch {
		return [];
	}
}

export async function fetchTrendingPostTags({
	limit = 20,
	signal,
	...transport
}: {
	limit?: number;
	signal?: AbortSignal;
} & PublicTransportOptions = {}): Promise<TrendingPostTag[]> {
	try {
		const res = await socialPublicClient(transport).suggestTrendingTags(
			{ maxResults: Math.min(Math.max(limit, 1), 50) },
			{ signal },
		);
		return res.tags.flatMap((tag) => {
			const name = normalizePostTag(tag.name);
			return name
				? [{ name, label: `#${name}`, count: Number(tag.postCount) }]
				: [];
		});
	} catch {
		return [];
	}
}
