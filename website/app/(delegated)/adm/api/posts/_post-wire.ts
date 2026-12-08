import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { DelegatedOperationSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/delegated_operation_pb";
import {
	type Post,
	PostSchema,
	PostStatus,
} from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import { imageUri } from "@/lib/media/image";
import { DelegatedRequestRejectedError } from "../_csrf";
import type { DelegatedConnectInput } from "../_forward";

type Wire = Record<string, unknown>;

function bad(code: "INVALID_BODY" | "INVALID_QUERY" = "INVALID_BODY"): never {
	throw new DelegatedRequestRejectedError(code, 400);
}

function optionalString(value: unknown): string | undefined {
	if (value === undefined || value === null) return undefined;
	if (typeof value !== "string") return bad();
	return value;
}

function stringList(value: unknown): string[] | undefined {
	if (value === undefined || value === null) return undefined;
	if (!Array.isArray(value) || value.some((v) => typeof v !== "string")) {
		return bad();
	}
	return value as string[];
}

export function operationOf(input: DelegatedConnectInput, body: Wire) {
	if (input.requestId === null) {
		throw new DelegatedRequestRejectedError("INVALID_IDEMPOTENCY_KEY", 400);
	}
	const reason = body.operationReason;
	if (typeof reason !== "string") return bad();
	const notify = body.notifySeller;
	if (notify !== undefined && typeof notify !== "boolean") return bad();
	return create(DelegatedOperationSchema, {
		requestId: input.requestId,
		operationReason: reason,
		...(notify === undefined ? {} : { notifySeller: notify }),
	});
}

export function bodyRecord(input: DelegatedConnectInput): Wire {
	if (input.json === undefined) return bad();
	if (
		!input.json ||
		typeof input.json !== "object" ||
		Array.isArray(input.json)
	) {
		return bad();
	}
	return input.json as Wire;
}

export function etagOf(body: Wire): string {
	const v = body.expectedVersion;
	if (typeof v !== "string" || v === "") return bad();
	return v;
}

const STATUS_BY_QUERY: Record<string, PostStatus> = {
	draft: PostStatus.DRAFT,
	published: PostStatus.PUBLISHED,
	unpublished: PostStatus.UNPUBLISHED,
};

export function statusFilter(query: URLSearchParams): PostStatus {
	const raw = query.get("status");
	if (raw === null || raw === "") return PostStatus.UNSPECIFIED;
	const status = STATUS_BY_QUERY[raw];
	if (status === undefined) return bad("INVALID_QUERY");
	return status;
}

export function pageSizeOf(query: URLSearchParams): number {
	const raw = query.get("page_size");
	if (raw === null) return 0;
	const n = Number(raw);
	if (!Number.isInteger(n) || n < 1 || n > 50) return bad("INVALID_QUERY");
	return n;
}

export function createFields(body: Wire) {
	const tokens = stringList(body.stagedTokens) ?? [];
	const products = stringList(body.productIds) ?? [];
	if (tokens.length > 1 || products.length > 1) return bad();
	return {
		body: optionalString(body.content) ?? "",
		imageStagedToken: tokens[0] ?? "",
		...(products[0] ? { productId: products[0] } : {}),
		hashtagInputs: stringList(body.tags) ?? [],
	};
}

export function updateFields(postId: string, etag: string, body: Wire) {
	const paths: string[] = [];
	const post = create(PostSchema, { id: postId, etag });
	if (body.content !== undefined) {
		post.body = optionalString(body.content) ?? "";
		paths.push("body");
	}
	const tokens = stringList(body.stagedTokens);
	if (tokens !== undefined) {
		if (tokens.length > 1) return bad();
		post.imageStagedToken = tokens[0] ?? "";
		paths.push("image_staged_token");
	}
	const products = stringList(body.productIds);
	if (products !== undefined) {
		if (products.length > 1) return bad();
		if (products[0]) post.productId = products[0];
		paths.push("product_id");
	}
	const tags = stringList(body.tags);
	if (tags !== undefined) {
		post.hashtagInputs = tags;
		paths.push("hashtag_inputs");
	}
	return { post, updateMask: fieldMask(PostSchema, paths) };
}

export function scheduleOf(body: Wire) {
	if (body.publishMode !== "scheduled") return undefined;
	const at = body.scheduledPublishAt;
	if (typeof at !== "string") return bad();
	const ms = Date.parse(at);
	if (!Number.isFinite(ms)) return bad();
	return timestampFromDate(new Date(ms));
}

const PUBLISH_STATUS = {
	[PostStatus.DRAFT]: "4401",
	[PostStatus.PUBLISHED]: "4402",
	[PostStatus.UNPUBLISHED]: "4403",
} as const;

function publishStatusOf(status: PostStatus): string | undefined {
	return PUBLISH_STATUS[status as keyof typeof PUBLISH_STATUS];
}

export function postDto(post: Post): Wire {
	const image = imageUri(post.image, "card");
	const publishStatus = publishStatusOf(post.status);
	return {
		postId: post.id,
		version: post.etag,
		content: post.body,
		imageKeys: image ? [image] : [],
		tags: post.hashtags.map((h) => h.display || h.name),
		products: post.productId ? [{ productId: post.productId }] : [],
		createdAt: post.createTime
			? new Date(Number(post.createTime.seconds) * 1000).toISOString()
			: "",
		...(publishStatus ? { publishStatus } : {}),
		...(post.takedownMeasureId
			? { takedownMeasureId: post.takedownMeasureId }
			: {}),
	};
}

export function mutationDto(post: Post | undefined, auditLogId: string): Wire {
	const resource = post ? postDto(post) : {};
	return {
		auditLogId,
		version: post?.etag ?? "",
		resource,
	};
}

export function listDto(posts: Post[], nextPageToken: string): Wire {
	return { records: posts.map(postDto), nextPageToken };
}

export function summaryDto(message: {
	postCounts: { status: PostStatus; count: bigint }[];
	scheduledPostCount: bigint;
}): Wire {
	const counts: Wire = {};
	let total = 0;
	for (const c of message.postCounts) {
		const code = publishStatusOf(c.status);
		if (code === undefined) continue;
		counts[code] = Number(c.count);
		total += Number(c.count);
	}
	return {
		countsByPublishStatus: counts,
		scheduledPostCount: Number(message.scheduledPostCount),
		total,
	};
}
