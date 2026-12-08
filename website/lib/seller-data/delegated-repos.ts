import {
	type DelegatedMutationMeta,
	delegatedFetch,
	type RepoFetcher,
} from "@/lib/api/delegated";
import type { MyPostDetail, PostListItem } from "@/lib/api/openapi-types";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import { createMediaUploadRepo } from "@/lib/media/upload";
import { createOrderRepo } from "@/lib/orders/repo";
import {
	type ProductListResult,
	type ProductWriteResult,
	type SellerProductListItem,
	type SellerProductRepo,
	type SkuWriteInput,
	toDescriptionWireInput,
} from "@/lib/products/seller-repo";
import type { SellerPostRepo, SellerStorefrontRepo } from "@/lib/seller/repo";
import type { SellerDataRepos } from "./scope";

const STOREFRONT_ROOT = "/storefront";
const PRODUCTS_ROOT = "/products";
const POSTS_ROOT = "/posts";
const MEDIA_ROOT = "/media/upload_sessions";
const ORDERS_ROOT = "/orders";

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

function newIdempotencyKey(): string {
	const random =
		typeof crypto !== "undefined" && "randomUUID" in crypto
			? crypto.randomUUID().replace(/-/g, "")
			: `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 12)}`;
	return `adm-${random}`;
}

function requireMeta(
	meta: DelegatedMutationMeta | undefined,
	operation: string,
): DelegatedMutationMeta {
	if (!meta || meta.operationReason.trim() === "") {
		throw new Error(
			`代行寫入「${operation}」缺少修改原因（operationReason）：這一欄是必填的，缺了後端一律回 9260。`,
		);
	}
	return meta;
}

function mutationBody(
	meta: DelegatedMutationMeta,
	extra: Record<string, unknown> = {},
): Record<string, unknown> {
	return {
		...(meta.expectedVersion === undefined
			? {}
			: { expectedVersion: meta.expectedVersion }),
		operationReason: meta.operationReason.trim(),
		notifySeller: meta.notifySeller ?? true,
		...extra,
	};
}

function str(value: unknown): string | undefined {
	return typeof value === "string" && value !== "" ? value : undefined;
}

function numOrUndefined(value: unknown): number | undefined {
	if (value == null || value === "") return undefined;
	const n = Number(value);
	return Number.isFinite(n) ? n : undefined;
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

export function createDelegatedStorefrontRepo(
	fetcher: RepoFetcher,
	storeId: string,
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
		fetchMyStore: async () => unavailable("讀取店面", root),
		updateMyStore: async (_update, meta) =>
			unavailable("儲存商店資訊", root, {
				method: "PATCH",
				json: mutationBody(requireMeta(meta, "儲存商店資訊")),
				idempotencyKey: newIdempotencyKey(),
			}),
		updateStoreLogo: async (_etag, stagedToken, meta) =>
			unavailable("更換商店頭像", `${root}/logo`, {
				method: "POST",
				json: mutationBody(requireMeta(meta, "更換商店頭像"), { stagedToken }),
				idempotencyKey: newIdempotencyKey(),
			}),
		updateStoreCover: async (_etag, stagedToken, meta) =>
			unavailable("更換商店封面", `${root}/cover`, {
				method: "POST",
				json: mutationBody(requireMeta(meta, "更換商店封面"), { stagedToken }),
				idempotencyKey: newIdempotencyKey(),
			}),
	};
}

export function mapDelegatedProductItem(raw: unknown): SellerProductListItem {
	const r = asRecord(raw);
	const imageKey = str(r.imageKey);
	return {
		id: str(r.productId) ?? "",
		version: str(r.version),
		name: str(r.name) ?? "",
		main_image: imageKey,
		image_url: imageKey,
		price_min: str(r.priceMin),
		price_max: str(r.priceMax),
		category_name: str(r.categoryName),
		stock: numOrUndefined(r.stockQty),
		sales_count: numOrUndefined(r.salesCount),
		status: str(r.status),
		status_label: str(r.statusLabel),
	};
}

function toDelegatedSkuInput(sku: SkuWriteInput): Record<string, unknown> {
	return {
		spec: sku.skuName,
		price: sku.price,
		salePrice: sku.salePrice ?? "",
		stockQty: sku.stockQty ?? "0",
		unit: sku.unit,
		weight: sku.weight ?? "",
		lengthCm: sku.lengthCm ?? "",
		widthCm: sku.widthCm ?? "",
		heightCm: sku.heightCm ?? "",
	};
}

export interface DelegatedBatchResultItem {
	productId: string;
	ok: boolean;
	code: number;
	version: string;
	auditLogId: string;
}

export interface DelegatedBatchResult {
	requested: number;
	succeeded: number;
	failed: number;
	results: DelegatedBatchResultItem[];
}

export interface DelegatedBatchUnpublishItem {
	productId: string;
	expectedVersion: string;
}

export const DELEGATED_BATCH_UNPUBLISH_MAX = 50;

export interface DelegatedProductCommands {
	batchUnpublish(
		items: readonly DelegatedBatchUnpublishItem[],
		meta: DelegatedMutationMeta,
	): Promise<DelegatedBatchResult>;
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

export function createDelegatedProductRepo(
	fetcher: RepoFetcher,
	storeId: string,
): SellerProductRepo & DelegatedProductCommands {
	const root = `${PRODUCTS_ROOT}/${encodeURIComponent(storeId)}`;
	const at = (id: number | string) =>
		`${root}/${encodeURIComponent(String(id))}`;

	return {
		async fetchSellerProducts({
			page = 1,
			pageSize = 20,
			status,
		} = {}): Promise<ProductListResult> {
			const query = new URLSearchParams({
				page: String(page),
				page_size: String(pageSize),
			});
			if (status != null) query.set("status", String(status));
			const env = await fetcher<unknown>(`${root}?${query}`);
			const data = asRecord(env.data);
			const records = Array.isArray(data.records) ? data.records : [];
			return {
				records: records.map(mapDelegatedProductItem),
				total: Number(data.total ?? records.length),
				page: Number(data.page ?? page),
				pageSize: Number(data.pageSize ?? pageSize),
			};
		},

		fetchSellerProductEdit() {
			return Promise.reject(new DelegatedRepoNotWiredError("商品編輯"));
		},
		fetchProductSkus() {
			return Promise.reject(new DelegatedRepoNotWiredError("商品規格"));
		},

		async createProduct(
			body,
			meta,
		): Promise<{ id?: number | string; version?: string }> {
			const checked = requireMeta(meta, "建立商品");
			const env = await fetcher<unknown>(root, {
				method: "POST",
				json: mutationBody(
					{
						operationReason: checked.operationReason,
						notifySeller: checked.notifySeller,
					},
					{
						name: body.name,
						categoryId: String(body.categoryId ?? ""),
						...(body.description === undefined
							? {}
							: { description: toDescriptionWireInput(body.description) }),
						...(body.images === undefined ? {} : { images: body.images }),
						skus: (body.skus ?? []).map(toDelegatedSkuInput),
						...(body.origin === undefined ? {} : { origin: body.origin }),
						...(body.hashtags === undefined ? {} : { hashtags: body.hashtags }),
					},
				),
				idempotencyKey: newIdempotencyKey(),
			});
			const data = asRecord(env.data);
			return {
				id: str(mutationResource(data).productId),
				version: str(data.version),
			};
		},

		updateProduct() {
			return Promise.reject(new DelegatedRepoNotWiredError("商品編輯"));
		},

		async updateProductStatus(id, status, meta): Promise<ProductWriteResult> {
			const publish = status === "4004";
			const checked = requireMeta(meta, publish ? "上架商品" : "下架商品");
			const env = await fetcher<unknown>(
				`${at(id)}/${publish ? "publish" : "unpublish"}`,
				{
					method: "POST",
					json: mutationBody(checked),
					idempotencyKey: newIdempotencyKey(),
				},
			);
			return { version: str(asRecord(env.data).version) };
		},

		deleteProduct() {
			return Promise.reject(new DelegatedEndpointMissingError("刪除商品"));
		},

		async batchUnpublish(items, meta): Promise<DelegatedBatchResult> {
			const checked = requireMeta(meta, "批次下架");
			if (items.length === 0 || items.length > DELEGATED_BATCH_UNPUBLISH_MAX) {
				throw new Error(
					`批次下架一次只能處理 1–${DELEGATED_BATCH_UNPUBLISH_MAX} 筆商品。`,
				);
			}
			const env = await fetcher<unknown>(`${root}/batch-unpublish`, {
				method: "POST",
				json: mutationBody(
					{
						operationReason: checked.operationReason,
						notifySeller: checked.notifySeller,
					},
					{ items: items.map((item) => ({ ...item })) },
				),
				idempotencyKey: newIdempotencyKey(),
			});
			const data = asRecord(env.data);
			const results = Array.isArray(data.results) ? data.results : [];
			return {
				requested: Number(data.requested ?? items.length),
				succeeded: Number(data.succeeded ?? 0),
				failed: Number(data.failed ?? 0),
				results: results.map((entry) => {
					const item = asRecord(entry);
					return {
						productId: String(item.productId ?? ""),
						ok: item.ok === true,
						code: Number(item.code ?? 0),
						version: String(item.version ?? ""),
						auditLogId: String(item.auditLogId ?? ""),
					};
				}),
			};
		},
	};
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
			const checked = requireMeta(meta, "建立貼文");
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
			const checked = requireMeta(meta, "編輯貼文");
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
				requireMeta(meta, publish ? "發布貼文" : "下架貼文"),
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
				requireMeta(meta, "發布貼文"),
				schedule
					? {
							publishMode: schedule.publishMode,
							...(schedule.scheduledPublishAt
								? { scheduledPublishAt: schedule.scheduledPublishAt }
								: {}),
						}
					: {},
			),
		unpublish: (postId, meta) =>
			command(`${at(postId)}/unpublish`, requireMeta(meta, "下架貼文")),
	};
}

export interface DelegatedRepoBundle {
	repos: SellerDataRepos;
	products: DelegatedProductCommands;
	posts: DelegatedPostCommands;
}

export function createDelegatedRepos(
	storeId: string,
	fetcher: RepoFetcher = delegatedFetch,
): DelegatedRepoBundle {
	const products = createDelegatedProductRepo(fetcher, storeId);
	const posts = createDelegatedPostRepo(fetcher, storeId);
	return {
		repos: {
			storefront: createDelegatedStorefrontRepo(fetcher, storeId),
			products,
			posts,
			orders: createOrderRepo(fetcher, {
				root: `${ORDERS_ROOT}/${encodeURIComponent(storeId)}`,
			}),
			media: createMediaUploadRepo(fetcher, { root: MEDIA_ROOT }),
		},
		products,
		posts,
	};
}
