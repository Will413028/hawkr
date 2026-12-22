import { createClient } from "@connectrpc/connect";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	type DelegatedMutationMeta,
	delegatedFetch,
	type RepoFetcher,
} from "@/lib/api/delegated";
import type { MyPostDetail, PostListItem } from "@/lib/api/openapi-types";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import { delegatedTransport } from "@/lib/connect/transport";
import { createMediaUploadRepo } from "@/lib/media/upload";
import { createOrderRepo } from "@/lib/orders/repo";
import type { SellerPostRepo, SellerStorefrontRepo } from "@/lib/seller/repo";
import type { SellerDataRepos } from "./scope";

const STOREFRONT_ROOT = "/storefront";
const POSTS_ROOT = "/posts";
const MEDIA_ROOT = "/media/upload_sessions";

export class DelegatedEndpointMissingError extends Error {
	constructor(operation: string) {
		super(
			`代行工作階段沒有「${operation}」這個能力，請回到 ADM 以治理流程處理。`,
		);
		this.name = "DelegatedEndpointMissingError";
	}
}

export class DelegatedRepoNotWiredError extends Error {
	constructor(operation: string) {
		super(`代行工作區的「${operation}」本期尚未接線。`);
		this.name = "DelegatedRepoNotWiredError";
	}
}

const ordersUnavailable: RepoFetcher = () =>
	Promise.reject(new DelegatedEndpointMissingError("orders.read"));

function newIdempotencyKey(): string {
	const random =
		typeof crypto !== "undefined" && "randomUUID" in crypto
			? crypto.randomUUID().replace(/-/g, "")
			: `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 12)}`;
	return `adm-${random}`;
}

function mutationBody(
	meta: DelegatedMutationMeta,
	extra: Record<string, unknown> = {},
): Record<string, unknown> {
	return {
		...(meta.expectedVersion === undefined
			? {}
			: { expectedVersion: meta.expectedVersion }),
		...extra,
	};
}

function str(value: unknown): string | undefined {
	return typeof value === "string" && value !== "" ? value : undefined;
}

function epochSeconds(value: unknown): number {
	const parsed = Date.parse(String(value ?? ""));
	return Number.isFinite(parsed) ? Math.floor(parsed / 1000) : 0;
}

type Wire = Record<string, unknown>;

function asRecord(value: unknown): Wire {
	return value && typeof value === "object" && !Array.isArray(value)
		? (value as Wire)
		: {};
}

function mutationResource(data: unknown): Wire {
	return asRecord(asRecord(data).resource);
}

function delegatedSellerClient(storeId: string) {
	return createClient(SellerAppService, delegatedTransport({ storeId }));
}

export function createDelegatedStorefrontRepo(
	fetcher: RepoFetcher,
	storeId: string,
	sellerClient: Pick<
		ReturnType<typeof delegatedSellerClient>,
		"getMyStore"
	> = delegatedSellerClient(storeId),
): SellerStorefrontRepo {
	const root = `${STOREFRONT_ROOT}/${encodeURIComponent(storeId)}`;

	async function unavailable(
		operation: string,
		path: string,
		init?: Parameters<RepoFetcher>[1],
	): Promise<never> {
		await fetcher<unknown>(path, init);
		throw new DelegatedRepoNotWiredError(operation);
	}

	return {
		fetchMyStore: () => sellerClient.getMyStore({}),
		updateMyStore: async (_update, meta) =>
			unavailable("儲存商店資訊", root, {
				method: "PATCH",
				json: mutationBody(meta ?? {}),
				idempotencyKey: newIdempotencyKey(),
			}),
		updateStoreLogo: async (_etag, stagedToken, meta) =>
			unavailable("更換商店頭像", `${root}/logo`, {
				method: "POST",
				json: mutationBody(meta ?? {}, { stagedToken }),
				idempotencyKey: newIdempotencyKey(),
			}),
		updateStoreCover: async (_etag, stagedToken, meta) =>
			unavailable("更換商店封面", `${root}/cover`, {
				method: "POST",
				json: mutationBody(meta ?? {}, { stagedToken }),
				idempotencyKey: newIdempotencyKey(),
			}),
	};
}

export interface DelegatedPostCommands {
	publish(
		postId: string | number,
		meta: DelegatedMutationMeta,
		schedule?: { publishMode: string; scheduledPublishAt?: string },
	): Promise<void>;
	unpublish(
		postId: string | number,
		meta: DelegatedMutationMeta,
	): Promise<void>;
}

export function mapDelegatedPost(raw: unknown, storeId: string): PostListItem {
	const r = asRecord(raw);
	const hiddenAt = r.hiddenAt == null ? undefined : epochSeconds(r.hiddenAt);
	return {
		id: str(r.postId) ?? "",
		sellerId: storeId,
		storeCode: "",
		sellerName: "",
		logoKey: "",
		content: str(r.content) ?? "",
		imageKeys: Array.isArray(r.imageKeys) ? (r.imageKeys as string[]) : [],
		tags: Array.isArray(r.tags) ? (r.tags as string[]) : [],
		product: null,
		commentCount: 0,
		likeCount: 0,
		shareCount: 0,
		viewCount: 0,
		isLiked: false,
		createdAt: epochSeconds(r.createdAt),
		...(hiddenAt ? { hiddenAt } : {}),
		...(str(r.hiddenReason) ? { hiddenReason: String(r.hiddenReason) } : {}),
		...(str(r.takedownMeasureId)
			? { takedownMeasureId: String(r.takedownMeasureId) }
			: {}),
		...(str(r.version) ? { etag: String(r.version) } : {}),
		...(str(r.publishStatus) ? { publishStatus: String(r.publishStatus) } : {}),
	};
}

export function mapDelegatedPostDetail(
	raw: unknown,
	storeId: string,
): MyPostDetail {
	const r = asRecord(raw);
	const products = Array.isArray(r.products) ? r.products : [];
	const hiddenAt = r.hiddenAt == null ? undefined : epochSeconds(r.hiddenAt);
	return {
		id: str(r.postId) ?? "",
		sellerId: storeId,
		sellerName: "",
		logoKey: "",
		content: str(r.content) ?? "",
		imageKeys: Array.isArray(r.imageKeys) ? (r.imageKeys as string[]) : [],
		tags: Array.isArray(r.tags) ? (r.tags as string[]) : [],
		products: products.map((entry) => {
			const p = asRecord(entry);
			return {
				id: str(p.productId) ?? "",
				imageKey: str(p.imageKey) ?? "",
				name: str(p.name) ?? "",
				price: str(p.price) ?? "",
			};
		}),
		commentCount: 0,
		likeCount: 0,
		shareCount: 0,
		viewCount: 0,
		isLiked: false,
		createdAt: epochSeconds(r.createdAt),
		...(hiddenAt ? { hiddenAt } : {}),
		...(str(r.hiddenReason) ? { hiddenReason: String(r.hiddenReason) } : {}),
		...(str(r.takedownMeasureId)
			? { takedownMeasureId: String(r.takedownMeasureId) }
			: {}),
		...(str(r.version) ? { etag: String(r.version) } : {}),
		...(str(r.publishStatus) ? { publishStatus: String(r.publishStatus) } : {}),
	};
}

function summaryTotal(env: { data?: unknown }): number {
	return Number(asRecord(env.data).total ?? 0);
}

export function createDelegatedPostRepo(
	fetcher: RepoFetcher,
	storeId: string,
): SellerPostRepo & DelegatedPostCommands {
	const root = `${POSTS_ROOT}/${encodeURIComponent(storeId)}`;
	const at = (id: number | string) =>
		`${root}/${encodeURIComponent(String(id))}`;

	async function command(
		path: string,
		meta: DelegatedMutationMeta,
		extra: Record<string, unknown> = {},
	): Promise<void> {
		await fetcher(path, {
			method: "POST",
			json: mutationBody(meta, extra),
			idempotencyKey: newIdempotencyKey(),
		});
	}

	return {
		async fetchSellerPostDetail(id): Promise<MyPostDetail> {
			const env = await fetcher<unknown>(at(id));
			return mapDelegatedPostDetail(env.data, storeId);
		},

		async fetchSellerPosts(_sellerId, params): Promise<PostListItem[]> {
			const env = await fetcher<unknown>(
				`${root}?page_size=${params?.pageSize ?? 50}`,
			);
			const data = asRecord(env.data);
			const records = Array.isArray(data.records) ? data.records : [];
			return records.map((record) => mapDelegatedPost(record, storeId));
		},

		async createSellerPost(
			body,
			meta,
		): Promise<{ id?: string; version?: string }> {
			const checked = meta ?? {};
			const env = await fetcher<unknown>(root, {
				method: "POST",
				json: mutationBody(checked, {
					content: body.content,
					stagedTokens: body.stagedToken ? [body.stagedToken] : [],
					tags: body.tags ?? [],
					productIds: body.productId ? [String(body.productId)] : [],
				}),
				idempotencyKey: newIdempotencyKey(),
			});
			const data = asRecord(env.data);
			const postId = mutationResource(data).postId;
			return {
				id: postId as unknown as string,
				version: str(data.version),
			};
		},

		async updateSellerPost(id, body, meta): Promise<void> {
			const checked = meta ?? {};
			await fetcher(at(id), {
				method: "PATCH",
				json: mutationBody(checked, {
					...(body.content === undefined ? {} : { content: body.content }),
					...(body.newStagedToken
						? { stagedTokens: [body.newStagedToken] }
						: {}),
					...(body.tags ? { tags: body.tags } : {}),
					...(body.productId === undefined
						? {}
						: { productIds: body.productId ? [String(body.productId)] : [] }),
				}),
				idempotencyKey: newIdempotencyKey(),
			});
		},

		setSellerPostPublishStatus(id, target, meta): Promise<void> {
			const publish = target === PostPublishStatus.PUBLISHED;
			return command(
				`${at(id)}/${publish ? "publish" : "unpublish"}`,
				meta ?? {},
			);
		},

		deleteSellerPost() {
			return Promise.reject(new DelegatedEndpointMissingError("刪除貼文"));
		},

		async fetchPostCount(): Promise<number> {
			return summaryTotal(await fetcher<unknown>(`${root}/summary`));
		},

		publish: (postId, meta, schedule) =>
			command(
				`${at(postId)}/publish`,
				meta ?? {},
				schedule
					? {
							publishMode: schedule.publishMode,
							...(schedule.scheduledPublishAt
								? { scheduledPublishAt: schedule.scheduledPublishAt }
								: {}),
						}
					: {},
			),
		unpublish: (postId, meta) => command(`${at(postId)}/unpublish`, meta ?? {}),
	};
}

export interface DelegatedRepoBundle {
	repos: SellerDataRepos;
	posts: DelegatedPostCommands;
}

export function createDelegatedRepos(
	storeId: string,
	fetcher: RepoFetcher = delegatedFetch,
): DelegatedRepoBundle {
	const posts = createDelegatedPostRepo(fetcher, storeId);
	return {
		repos: {
			storefront: createDelegatedStorefrontRepo(fetcher, storeId),
			posts,
			orders: createOrderRepo(ordersUnavailable),
			media: createMediaUploadRepo(fetcher, { root: MEDIA_ROOT }),
		},
		posts,
	};
}
