import { create } from "@bufbuild/protobuf";
import { timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import type { Client } from "@connectrpc/connect";
import {
	type Post,
	PostSchema,
	PostStatus,
	type SocialAppService,
} from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import type { MyPostDetail, PostListItem } from "../api/openapi-types";
import { PostPublishStatus } from "../codemeta/enums";
import { imageUri } from "../media/image";
import { postToDetail, postToListItem } from "./repo";

export type OwnerPostClient = Client<typeof SocialAppService>;

export function publishStatusOf(status: PostStatus): string | undefined {
	switch (status) {
		case PostStatus.DRAFT:
			return PostPublishStatus.DRAFT;
		case PostStatus.PUBLISHED:
			return PostPublishStatus.PUBLISHED;
		case PostStatus.UNPUBLISHED:
			return PostPublishStatus.UNPUBLISHED;
		default:
			return undefined;
	}
}

function scheduleOf(post: Post): { scheduledPublishAt?: string } {
	const at = post.pendingSchedule?.publishTime;
	return at ? { scheduledPublishAt: timestampDate(at).toISOString() } : {};
}

export function ownerListItem(post: Post): PostListItem {
	const item = postToListItem(post);
	const image = imageUri(post.image, "card");
	const publishStatus = publishStatusOf(post.status);
	return {
		...item,
		imageKeys: image ? [image] : [],
		...(publishStatus ? { publishStatus } : {}),
		...scheduleOf(post),
		...(post.updateTime
			? {
					updatedAt: Math.floor(
						timestampDate(post.updateTime).getTime() / 1000,
					),
				}
			: {}),
		...(post.takedownMeasureId
			? { takedownMeasureId: post.takedownMeasureId }
			: {}),
	};
}

export function ownerDetail(post: Post): MyPostDetail {
	const detail = postToDetail(post);
	const publishStatus = publishStatusOf(post.status);
	return {
		...detail,
		products:
			detail.products.length > 0
				? detail.products
				: post.productId
					? [{ id: post.productId, imageKey: "", name: "", price: "" }]
					: [],
		...(post.etag ? { etag: post.etag } : {}),
		...(publishStatus ? { publishStatus } : {}),
		...scheduleOf(post),
		...(post.takedownMeasureId
			? { takedownMeasureId: post.takedownMeasureId }
			: {}),
	};
}

export type PostRelease =
	| { kind: "draft" }
	| { kind: "publish" }
	| { kind: "schedule"; publishTime: Date };

export interface OwnerCreateInput {
	content: string;
	stagedToken?: string;
	productId?: string;
	tags?: string[];
	release: PostRelease;
}

export interface OwnerUpdateInput {
	content: string;

	newStagedToken?: string;
	removeImage?: boolean;

	productId?: string | null;
	tags?: string[];
}

export type PostListFilter =
	| "all"
	| "published"
	| "scheduled"
	| "draft"
	| "unpublished";

export interface PostListPage {
	items: PostListItem[];
	nextPageToken: string;
}

export type PostCounts = Record<PostListFilter, number>;

const LIST_FILTERS: Record<
	PostListFilter,
	{ status?: PostStatus; hasPendingSchedule?: boolean }
> = {
	all: {},
	published: { status: PostStatus.PUBLISHED },
	scheduled: { hasPendingSchedule: true },
	draft: { status: PostStatus.DRAFT, hasPendingSchedule: false },
	unpublished: { status: PostStatus.UNPUBLISHED, hasPendingSchedule: false },
};

export function postCountsOf(
	rows: readonly {
		status: PostStatus;
		count: bigint;
		scheduledCount: bigint;
	}[],
): PostCounts {
	const counts: PostCounts = {
		all: 0,
		published: 0,
		scheduled: 0,
		draft: 0,
		unpublished: 0,
	};
	for (const row of rows) {
		const total = Number(row.count);
		const scheduled = Number(row.scheduledCount);
		counts.all += total;
		counts.scheduled += scheduled;
		if (row.status === PostStatus.PUBLISHED) counts.published = total;
		if (row.status === PostStatus.DRAFT) counts.draft = total - scheduled;
		if (row.status === PostStatus.UNPUBLISHED)
			counts.unpublished = total - scheduled;
	}
	return counts;
}

function releaseOf(release: PostRelease) {
	switch (release.kind) {
		case "publish":
			return { case: "publishNow" as const, value: {} };
		case "schedule":
			return {
				case: "publishTime" as const,
				value: timestampFromDate(release.publishTime),
			};
		case "draft":
			return { case: undefined };
	}
}

export function createOwnerPostApi(client: OwnerPostClient) {
	function requireEtag(etag: string | undefined): string {
		if (!etag) throw new Error("post etag missing");
		return etag;
	}

	return {
		async create(
			body: OwnerCreateInput,
			requestId: string,
		): Promise<{ id: string }> {
			const res = await client.createPost({
				body: body.content,
				imageStagedToken: body.stagedToken ?? "",
				...(body.productId ? { productId: body.productId } : {}),
				hashtagInputs: body.tags ?? [],
				release: releaseOf(body.release),
				requestId,
			});
			if (!res.post) throw new Error("post missing");
			return { id: res.post.id };
		},

		async update(
			id: string,
			body: OwnerUpdateInput,
			etag: string | undefined,
			requestId: string,
		): Promise<void> {
			const version = requireEtag(etag);
			const paths = ["body"];
			if (body.newStagedToken || body.removeImage)
				paths.push("image_staged_token");
			if (body.productId !== undefined) paths.push("product_id");
			if (body.tags) paths.push("hashtag_inputs");
			await client.updatePost({
				post: create(PostSchema, {
					id,
					body: body.content,
					etag: version,
					imageStagedToken: body.newStagedToken ?? "",
					...(body.productId ? { productId: body.productId } : {}),
					hashtagInputs: body.tags ?? [],
				}),
				updateMask: fieldMask(PostSchema, paths),
				requestId,
			});
		},

		async setPublished(
			id: string,
			published: boolean,
			etag: string | undefined,
		): Promise<void> {
			const version = requireEtag(etag);
			const req = { postId: id, etag: version, requestId: crypto.randomUUID() };
			if (published) await client.publishPost(req);
			else await client.unpublishPost(req);
		},

		async schedule(
			id: string,
			publishTime: Date,
			etag: string | undefined,
		): Promise<void> {
			await client.schedulePost({
				postId: id,
				etag: requireEtag(etag),
				publishTime: timestampFromDate(publishTime),
				requestId: crypto.randomUUID(),
			});
		},

		async cancelSchedule(id: string, etag: string | undefined): Promise<void> {
			await client.cancelPostSchedule({
				postId: id,
				etag: requireEtag(etag),
				requestId: crypto.randomUUID(),
			});
		},

		async remove(id: string, etag: string | undefined): Promise<void> {
			await client.deletePost({
				postId: id,
				etag: requireEtag(etag),
				requestId: crypto.randomUUID(),
			});
		},

		async detail(id: string): Promise<MyPostDetail> {
			const res = await client.getMyPost({ postId: id });
			if (!res.post) throw new Error("post missing");
			return ownerDetail(res.post);
		},

		async counts(): Promise<PostCounts> {
			const res = await client.getStoreSocialSummary({});
			return postCountsOf(res.postCounts);
		},

		async list(
			pageSize: number,
			filter: PostListFilter = "all",
			pageToken = "",
		): Promise<PostListPage> {
			const res = await client.listMyPosts({
				pageSize,
				pageToken,
				...LIST_FILTERS[filter],
			});
			return {
				items: res.posts.map(ownerListItem),
				nextPageToken: res.nextPageToken,
			};
		},

		async listPublished(
			pageSize: number,
			pageToken = "",
		): Promise<PostListPage> {
			const res = await client.listMyPosts({
				pageSize,
				pageToken,
				status: PostStatus.PUBLISHED,
			});
			return {
				items: res.posts.map(ownerListItem),
				nextPageToken: res.nextPageToken,
			};
		},
	};
}
