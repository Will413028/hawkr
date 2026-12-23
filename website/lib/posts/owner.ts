import { create } from "@bufbuild/protobuf";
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

export function ownerListItem(post: Post): PostListItem {
	const item = postToListItem(post);
	const image = imageUri(post.image, "card");
	const publishStatus = publishStatusOf(post.status);
	return {
		...item,
		imageKeys: image ? [image] : [],
		...(publishStatus ? { publishStatus } : {}),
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
		...(post.takedownMeasureId
			? { takedownMeasureId: post.takedownMeasureId }
			: {}),
	};
}

export interface OwnerCreateInput {
	content: string;
	stagedToken?: string;
	productId?: string;
	tags?: string[];
}

export interface OwnerUpdateInput {
	content: string;

	newStagedToken?: string;

	productId?: string | null;
	tags?: string[];
}

export function createOwnerPostApi(client: OwnerPostClient) {
	function requireEtag(etag: string | undefined): string {
		if (!etag) throw new Error("post etag missing");
		return etag;
	}

	return {
		async create(body: OwnerCreateInput): Promise<{ id: string }> {
			const res = await client.createPost({
				body: body.content,
				imageStagedToken: body.stagedToken ?? "",
				...(body.productId ? { productId: body.productId } : {}),
				hashtagInputs: body.tags ?? [],
				release: { case: "publishNow", value: {} },
				requestId: crypto.randomUUID(),
			});
			if (!res.post) throw new Error("post missing");
			return { id: res.post.id };
		},

		async update(
			id: string,
			body: OwnerUpdateInput,
			etag: string | undefined,
		): Promise<void> {
			const version = requireEtag(etag);
			const paths = ["body"];
			if (body.newStagedToken) paths.push("image_staged_token");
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
				requestId: crypto.randomUUID(),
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

		async remove(id: string, etag?: string): Promise<void> {
			await client.deletePost({
				postId: id,
				etag: etag ?? "",
				requestId: crypto.randomUUID(),
			});
		},

		async detail(id: string): Promise<MyPostDetail> {
			const res = await client.getMyPost({ postId: id });
			if (!res.post) throw new Error("post missing");
			return ownerDetail(res.post);
		},

		async count(): Promise<number> {
			const res = await client.getStoreSocialSummary({});
			return res.postCounts.reduce((sum, c) => sum + Number(c.count), 0);
		},

		async list(pageSize: number): Promise<PostListItem[]> {
			const res = await client.listMyPosts({ pageSize });
			return res.posts.map(ownerListItem);
		},

		async listPublished(
			pageSize: number,
			pageToken = "",
		): Promise<{ items: PostListItem[]; nextPageToken: string }> {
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
