import { fetchProducts } from "../api";
import { ApiClientError, apiClient, authedFetch } from "../api/client";
import type { DelegatedMutationMeta, RepoFetcher } from "../api/delegated";

export interface SellerProductListItem {
	id: number | string;

	version?: string;
	name: string;

	main_image?: string;

	image_url?: string;

	price?: string;

	price_min?: string;
	price_max?: string;

	list_price_min?: string;
	list_price_max?: string;

	sale_price_min?: string;
	sale_price_max?: string;

	category_id?: string | number;

	category_name?: string;
	origin?: string;

	rating?: string;

	stock?: number;

	inventory_value?: number;
	sales_count?: number;

	favorite_count?: number;

	status?: string | number;

	status_label?: string;

	hashtags?: Array<string | { name?: string }>;

	owner_id?: string;
	created_at?: number | string;
}

export interface SellerProductDetail extends SellerProductListItem {
	description?: string | ProductDescription;
	images?: ProductImageDraft[];
	category_id?: number;
	category_name?: string;

	tags?: string[];

	origin?: string;

	preorder_ship_at?: string | null;

	low_stock_threshold?: number;

	expiry_days?: number;

	max_per_order?: number;

	show_sale_countdown?: boolean;
	skus?: ProductSku[];
}

export interface SkuShippingMethod {
	type: string;
	fee_payer: string;
	free_threshold: string;
}

export interface ProductSku {
	id: string;
	sku_name?: string;
	spec_name?: string;
	price?: string;

	original_price?: string;

	sale_price?: string;
	stock?: number;

	unit?: string;
	weight?: string;

	length_cm?: string;
	width_cm?: string;
	height_cm?: string;
	shipping_methods?: SkuShippingMethod[];
}

export interface ProductListResult {
	records: SellerProductListItem[];
	total: number;
	page: number;
	pageSize: number;
}

interface ServerListEnv {
	records?: SellerProductListItem[];
	list?: SellerProductListItem[];
	total?: number | string;
	page?: number | string;
	pageSize?: number | string;
	page_size?: number | string;
}

function num(value: unknown): number | undefined {
	if (value == null || value === "") return undefined;
	const n = Number(value);
	return Number.isFinite(n) ? n : undefined;
}

function str(value: unknown): string | undefined {
	if (value == null) return undefined;
	const s = String(value).trim();
	return s ? s : undefined;
}

function mapWireItem(raw: unknown): SellerProductListItem {
	const r = (raw ?? {}) as Record<string, unknown>;
	const imageUrl =
		str(r.imageKey) ?? str((r.imageKeys as unknown[] | undefined)?.[0]);
	return {
		id: (r.id ?? "") as string | number,
		name: (r.name as string) ?? "",
		main_image: imageUrl,
		image_url: imageUrl,
		price: str(r.price),
		price_min: str(r.price_min) ?? str(r.priceMin),
		price_max: str(r.price_max) ?? str(r.priceMax),
		list_price_min: str(r.list_price_min) ?? str(r.listPriceMin),
		list_price_max: str(r.list_price_max) ?? str(r.listPriceMax),
		sale_price_min: str(r.sale_price_min) ?? str(r.salePriceMin),
		sale_price_max: str(r.sale_price_max) ?? str(r.salePriceMax),
		category_id: str(r.category_id) ?? str(r.categoryId),
		category_name: str(r.category_name) ?? str(r.categoryName),
		origin: str(r.origin),
		rating: str(r.rating),
		stock: num(r.stock),
		inventory_value:
			num(r.inventory_value) ?? num(r.inventoryValue) ?? num(r.stockValue),
		sales_count: num(r.sales_count) ?? num(r.salesCount),
		favorite_count:
			num(r.favorite_count) ?? num(r.favoriteCount) ?? num(r.favorites_count),
		status: (r.status as string | number | undefined) ?? undefined,
		hashtags: Array.isArray(r.hashtags)
			? (r.hashtags as Array<string | { name?: string }>)
			: Array.isArray(r.tags)
				? (r.tags as Array<string | { name?: string }>)
				: undefined,
		owner_id: str(r.owner_id) ?? str(r.ownerId),
		created_at: (r.created_at ?? r.createdAt) as number | string | undefined,
	};
}

function normalizeList(d: unknown, fallbackSize: number): ProductListResult {
	if (Array.isArray(d)) {
		return {
			records: d.map(mapWireItem),
			total: d.length,
			page: 1,
			pageSize: fallbackSize,
		};
	}
	const env = (d ?? {}) as ServerListEnv;
	const rawRecords = (env.records ?? env.list ?? []) as unknown[];
	return {
		records: rawRecords.map(mapWireItem),
		total: Number(env.total ?? rawRecords.length),
		page: Number(env.page ?? 1),
		pageSize: Number(env.pageSize ?? env.page_size ?? fallbackSize),
	};
}

export interface SellerProductListParams {
	page?: number;
	pageSize?: number;
	status?: number | string;
}

export interface ProductWriteResult {
	version?: string;
}

export interface ProductCreateResult extends ProductWriteResult {
	id?: number | string;
}

export interface SellerProductRepo {
	fetchSellerProducts(
		params?: SellerProductListParams,
	): Promise<ProductListResult>;
	fetchSellerProductEdit(
		id: number | string,
	): Promise<SellerProductDetail | null>;
	fetchProductSkus(id: number | string): Promise<ProductSku[]>;

	createProduct(
		body: ProductWriteBody,
		meta?: DelegatedMutationMeta,
	): Promise<ProductCreateResult>;
	updateProduct(
		id: number | string,
		body: Partial<ProductWriteBody>,
		meta?: DelegatedMutationMeta,
	): Promise<void>;

	updateProductStatus(
		id: number | string,
		status: "4003" | "4004",
		meta?: DelegatedMutationMeta,
	): Promise<ProductWriteResult>;
	deleteProduct(id: number | string): Promise<void>;
}

export interface SellerProductRepoOptions {
	root?: string;
}

export function createSellerProductRepo(
	fetcher: RepoFetcher,
	options: SellerProductRepoOptions = {},
): SellerProductRepo {
	const root = options.root ?? "/app/products";
	const at = (id: number | string) =>
		`${root}/${encodeURIComponent(String(id))}`;

	return {
		async fetchSellerProducts({
			page = 1,
			pageSize = 20,
			status,
		}: SellerProductListParams = {}): Promise<ProductListResult> {
			const qs = new URLSearchParams({
				page: String(page),
				page_size: String(pageSize),
			});
			if (status != null) qs.set("status", String(status));
			const env = await fetcher<unknown>(`${root}?${qs}`);
			return normalizeList(env.data, pageSize);
		},

		async fetchSellerProductEdit(
			id: number | string,
		): Promise<SellerProductDetail | null> {
			try {
				const env = await fetcher<SellerProductDetail>(at(id));
				return env.data ?? null;
			} catch (error) {
				if (error instanceof ApiClientError && error.status === 404) {
					return null;
				}
				throw error;
			}
		},

		async fetchProductSkus(id: number | string): Promise<ProductSku[]> {
			const env = await fetcher<
				{ skus?: unknown[]; records?: unknown[] } | unknown[]
			>(`${at(id)}/skus`, {
				throwOnHttpError: false,
			});
			const raw = Array.isArray(env.data)
				? env.data
				: (env.data?.skus ?? env.data?.records ?? []);
			return raw.map(mapWireSku);
		},

		async createProduct(body: ProductWriteBody): Promise<ProductCreateResult> {
			const env = await fetcher<ProductCreateResult>(root, {
				method: "POST",
				json: {
					idempotencyKey: body.idempotencyKey ?? newIdempotencyKey(),
					...body,
				},
			});
			return env.data ?? {};
		},

		async updateProduct(
			id: number | string,
			body: Partial<ProductWriteBody>,
		): Promise<void> {
			await fetcher(at(id), {
				method: "PUT",
				json: {
					idempotencyKey: body.idempotencyKey ?? newIdempotencyKey(),
					...body,
				},
			});
		},

		async updateProductStatus(
			id: number | string,
			status: "4003" | "4004",
		): Promise<ProductWriteResult> {
			await fetcher(`${at(id)}/status`, {
				method: "PUT",
				json: { status },
			});
			return {};
		},

		async deleteProduct(id: number | string): Promise<void> {
			await fetcher(at(id), { method: "DELETE" });
		},
	};
}

export const sellerProductRepo = createSellerProductRepo(authedFetch);

export const fetchSellerProducts: SellerProductRepo["fetchSellerProducts"] = (
	params,
) => sellerProductRepo.fetchSellerProducts(params);

export async function fetchSellerSalesCounts(
	sellerStoreId: string | number,
	pageSize = 100,
): Promise<Map<string, number>> {
	const map = new Map<string, number>();
	if (sellerStoreId == null || sellerStoreId === "") return map;
	try {
		const env = await fetchProducts("", 1, pageSize, undefined, undefined, {
			sellerStoreIds: [sellerStoreId],
		});
		const records = ((env as { data?: { records?: unknown[] } })?.data
			?.records ?? []) as Array<Record<string, unknown>>;
		for (const r of records) {
			const id = r.id != null ? String(r.id) : "";
			const sales = num(r.salesCount) ?? num(r.sales_count);
			if (id && sales != null) map.set(id, sales);
		}
	} catch {}
	return map;
}

export const fetchSellerProductEdit: SellerProductRepo["fetchSellerProductEdit"] =
	(id) => sellerProductRepo.fetchSellerProductEdit(id);

function mapWireSku(raw: unknown): ProductSku {
	const r = (raw ?? {}) as Record<string, unknown>;
	return {
		id: typeof r.id === "string" ? r.id : r.id != null ? String(r.id) : "",
		sku_name: str(r.skuName) ?? str(r.sku_name),
		spec_name: str(r.specName) ?? str(r.spec_name),
		price: str(r.price),
		original_price: str(r.originalPrice) ?? str(r.original_price),
		sale_price: str(r.salePrice) ?? str(r.sale_price),
		stock: num(r.stockQty) ?? num(r.stock),
		unit: str(r.unit),
		weight: str(r.weight),
	};
}

export const fetchProductSkus: SellerProductRepo["fetchProductSkus"] = (id) =>
	sellerProductRepo.fetchProductSkus(id);

export interface InlineRun {
	text: string;
	bold?: boolean;
	italic?: boolean;
	underline?: boolean;
	color?: string;
	href?: string;
}

export interface ProductDescriptionBlock {
	type: "text" | "table" | "list" | "image";
	id?: string;

	runs?: InlineRun[];
	content?: string;

	tableJson?: string;

	listJson?: string;
	assetId?: string;
	stagedToken?: string;

	imageKey?: string;

	imageUrl?: string;
	alt?: string;
	width?: string;
	height?: string;
	style?: Record<string, unknown>;
}

export type ProductImageInput = { stagedToken: string } | { assetId: string };

export interface ProductImageDraft {
	url: string;
	assetId?: string;
	stagedToken?: string;
}

export type ImageGalleryUpdate =
	| ProductImageDraft[]
	| ((prev: ProductImageDraft[]) => ProductImageDraft[]);

export type BlockTextStyle = {
	fontSize?: string;
	fontWeight?: 400 | 700;
	fontStyle?: "italic";
	textDecoration?: "underline";
	textAlign?: "left" | "center" | "right";
	color?: string;
};

export const BLOCK_FONT_SIZES: ReadonlyArray<{
	value: string;
	label: string;
}> = [
	{ value: "14px", label: "小" },
	{ value: "16px", label: "內文" },
	{ value: "20px", label: "大" },
	{ value: "26px", label: "標題" },
];

export const BLOCK_COLOR_PRESETS: ReadonlyArray<{
	value: string;
	label: string;
}> = [
	{ value: "#222222", label: "深灰" },
	{ value: "#555555", label: "灰" },
	{ value: "#228b57", label: "綠" },
	{ value: "#c0392b", label: "紅" },
	{ value: "#d68910", label: "橙" },
	{ value: "#2874a6", label: "藍" },
];

const FONT_SIZE_VALUES = new Set(BLOCK_FONT_SIZES.map((o) => o.value));
const TEXT_ALIGN_VALUES = new Set(["left", "center", "right"]);
const HEX_COLOR = /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/;

export function sanitizeBlockStyle(input: unknown): BlockTextStyle {
	if (!input || typeof input !== "object") return {};
	const raw = input as Record<string, unknown>;
	const out: BlockTextStyle = {};
	if (typeof raw.fontSize === "string" && FONT_SIZE_VALUES.has(raw.fontSize)) {
		out.fontSize = raw.fontSize;
	}
	const weight = Number(raw.fontWeight);
	if (weight === 700) out.fontWeight = 700;
	if (raw.fontStyle === "italic") out.fontStyle = "italic";
	if (raw.textDecoration === "underline") out.textDecoration = "underline";
	if (
		typeof raw.textAlign === "string" &&
		TEXT_ALIGN_VALUES.has(raw.textAlign)
	) {
		out.textAlign = raw.textAlign as "left" | "center" | "right";
	}
	if (typeof raw.color === "string" && HEX_COLOR.test(raw.color)) {
		out.color = raw.color;
	}
	return out;
}

export interface ProductDescription {
	version: "1.0";
	blocks: ProductDescriptionBlock[];
}

export function toDescriptionWireInput(description: ProductDescription): {
	version: string;
	blocks: ProductDescriptionBlock[];
} {
	return {
		version: description.version,
		blocks: description.blocks.map((block) => {
			const { imageUrl: _imageUrl, ...rest } = block;
			return rest;
		}),
	};
}

function newIdempotencyKey(): string {
	if (
		typeof crypto !== "undefined" &&
		typeof crypto.randomUUID === "function"
	) {
		return crypto.randomUUID();
	}
	return `key-${Date.now()}-${Math.random().toString(36).slice(2, 12)}`;
}

export function parseDescription(
	input: string | ProductDescription | null | undefined,
): ProductDescription {
	if (!input) return { version: "1.0", blocks: [] };
	if (typeof input === "string") {
		const text = input.trim();
		if (!text) return { version: "1.0", blocks: [] };
		if (text.startsWith("{") && text.includes("blocks")) {
			try {
				const parsed = JSON.parse(text) as ProductDescription;
				if (parsed?.version === "1.0" && Array.isArray(parsed.blocks)) {
					return parsed;
				}
			} catch {}
		}
		return {
			version: "1.0",
			blocks: [{ type: "text", content: text }],
		};
	}
	return {
		version: "1.0",
		blocks: Array.isArray(input.blocks) ? input.blocks : [],
	};
}

export function compactDescription(
	doc: ProductDescription,
): ProductDescription {
	return {
		version: "1.0",
		blocks: doc.blocks.filter((b) => {
			if (b.type === "text") {
				return Boolean(
					b.runs?.some((r) => r.text?.trim()) || b.content?.trim(),
				);
			}
			if (b.type === "image") {
				return Boolean(b.assetId || b.stagedToken || b.imageKey);
			}
			return true;
		}),
	};
}

export interface CategoryNode {
	id: string | number;
	name: string;
	parentId?: string | number | null;
	parentName?: string;
	status?: string;
	children?: CategoryNode[];
}

export async function fetchCategoryTree(): Promise<CategoryNode[]> {
	const env = await authedFetch<CategoryNode[]>("/app/categories/tree");
	return Array.isArray(env.data) ? env.data : [];
}

export async function fetchPublicCategoryTree(): Promise<CategoryNode[]> {
	const { data } =
		await apiClient.public.get<CategoryNode[]>("/categories/tree");
	return Array.isArray(data) ? data : [];
}

export interface CreateCategoryInput {
	parentId: string | number;
	name: string;
}

export async function createCategory(
	input: CreateCategoryInput,
): Promise<CategoryNode> {
	const env = await authedFetch<CategoryNode>("/app/categories", {
		method: "POST",
		json: {
			parentId: String(input.parentId),
			name: input.name.trim(),
		},
	});
	const category = env.data;
	if (!category || category.id == null || !category.name) {
		throw new Error("分類服務回傳資料不完整");
	}
	return category;
}

export function categoryDropdownItems(
	nodes: readonly CategoryNode[],
): { value: string; label: string }[] {
	return nodes.map((node) => ({ value: String(node.id), label: node.name }));
}

export function findCategoryPath(
	tree: CategoryNode[],
	targetId: number | string | undefined,
): [string, string, string] {
	if (targetId == null || targetId === "") return ["", "", ""];
	const target = String(targetId);
	for (const l1 of tree) {
		if (String(l1.id) === target) return [String(l1.id), "", ""];
		for (const l2 of l1.children ?? []) {
			if (String(l2.id) === target) {
				return [String(l1.id), String(l2.id), ""];
			}
			for (const l3 of l2.children ?? []) {
				if (String(l3.id) === target) {
					return [String(l1.id), String(l2.id), String(l3.id)];
				}
			}
		}
	}
	return ["", "", ""];
}

export function upsertCategoryNode(
	tree: CategoryNode[],
	parentId: string | number,
	category: CategoryNode,
): CategoryNode[] {
	const parentKey = String(parentId);
	let foundParent = false;

	const visit = (nodes: CategoryNode[]): CategoryNode[] =>
		nodes.map((node) => {
			if (String(node.id) === parentKey) {
				foundParent = true;
				const children = [...(node.children ?? [])];
				const existingIndex = children.findIndex(
					(child) => String(child.id) === String(category.id),
				);
				const normalized = {
					...category,
					parentId: category.parentId ?? parentId,
					children: category.children ?? [],
				};
				if (existingIndex >= 0) children[existingIndex] = normalized;
				else children.push(normalized);
				children.sort((a, b) =>
					String(a.name).localeCompare(String(b.name), "zh-Hant"),
				);
				return { ...node, children };
			}

			if (!node.children?.length) return node;
			const children = visit(node.children);
			return children === node.children ? node : { ...node, children };
		});

	const next = visit(tree);
	return foundParent ? next : tree;
}

export interface SkuWriteInput {
	id?: string;
	skuName: string;
	price: string;
	salePrice?: string;

	stockQty?: string;
	unit: string;
	weight?: string;
	lengthCm?: string;
	widthCm?: string;
	heightCm?: string;
	shippingMethods?: Array<{
		type: string;
		feePayer: string;
		freeThreshold: string;
	}>;
}

export interface ProductWriteBody {
	idempotencyKey?: string;
	name: string;
	description?: ProductDescription;
	categoryId?: string;
	origin?: string;
	images?: ProductImageInput[];
	hashtags?: string[];
	skus?: SkuWriteInput[];
	status?: string | number;

	updateHashtags?: boolean;
}

export const createProduct: SellerProductRepo["createProduct"] = (body, meta) =>
	sellerProductRepo.createProduct(body, meta);

export const updateProduct: SellerProductRepo["updateProduct"] = (
	id,
	body,
	meta,
) => sellerProductRepo.updateProduct(id, body, meta);

export const PRODUCT_STATUS = { ON: "4004", OFF: "4003" } as const;

export const updateProductStatus: SellerProductRepo["updateProductStatus"] = (
	id,
	status,
	meta,
) => sellerProductRepo.updateProductStatus(id, status, meta);

export const deleteProduct: SellerProductRepo["deleteProduct"] = (id) =>
	sellerProductRepo.deleteProduct(id);
