import {
	type DelegatedMutationMeta,
	delegatedFetch,
	type RepoFetcher,
} from "@/lib/api/delegated";
import { ossImageUrl } from "@/lib/media/cdn";
import {
	type ProductDescription,
	type ProductDescriptionBlock,
	toDescriptionWireInput,
} from "@/lib/products/seller-repo";

export interface DelegatedProductImage {
	assetId: string;
	imageKey: string;
}

export interface DelegatedProductShippingMethod {
	type: string;
	freeThreshold: string;
	feePayer: string;
}

export interface DelegatedProductSku {
	skuId: string;
	spec: string;
	price: string;
	salePrice: string;
	stockQty: string;
	unit: string;
	weight: string;
	lengthCm: string;
	widthCm: string;
	heightCm: string;
	shippingMethods: DelegatedProductShippingMethod[];
}

export interface DelegatedProductDetail {
	productId: string;

	version: string;
	name: string;
	status: string;
	statusLabel: string;
	purchasable: boolean;
	publicationState: string;
	categoryId: string;
	categoryName: string;
	description: ProductDescription;
	images: DelegatedProductImage[];
	origin: string;
	hashtags: string[];
	skus: DelegatedProductSku[];

	priceMin: string;
	priceMax: string;
	stockQty: string;
	salesCount: string;
}

export type DelegatedProductImageInput =
	| { stagedToken: string }
	| { assetId: string };

export interface DelegatedProductSkuInput {
	skuId: string;
	spec?: string;
	price?: string;
	salePrice?: string;
	stockQty?: string;
	unit?: string;
	weight?: string;
	lengthCm?: string;
	widthCm?: string;
	heightCm?: string;
}

export interface DelegatedProductPatch {
	name?: string;
	categoryId?: string;
	origin?: string;
	hashtags?: string[];
	description?: ProductDescription;
	images?: DelegatedProductImageInput[];
	skus?: DelegatedProductSkuInput[];
}

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function str(value: unknown): string {
	return typeof value === "string" ? value : "";
}

function strings(value: unknown): string[] {
	return Array.isArray(value) ? value.filter((v) => typeof v === "string") : [];
}

function readImage(value: unknown): DelegatedProductImage {
	const raw = isRecord(value) ? value : {};
	return { assetId: str(raw.assetId), imageKey: str(raw.imageKey) };
}

function readShippingMethod(value: unknown): DelegatedProductShippingMethod {
	const raw = isRecord(value) ? value : {};
	return {
		type: str(raw.type),
		freeThreshold: str(raw.freeThreshold),
		feePayer: str(raw.feePayer),
	};
}

function readSku(value: unknown): DelegatedProductSku {
	const raw = isRecord(value) ? value : {};
	return {
		skuId: str(raw.skuId),
		spec: str(raw.spec),
		price: str(raw.price),
		salePrice: str(raw.salePrice),
		stockQty: str(raw.stockQty),
		unit: str(raw.unit),
		weight: str(raw.weight),
		lengthCm: str(raw.lengthCm),
		widthCm: str(raw.widthCm),
		heightCm: str(raw.heightCm),
		shippingMethods: Array.isArray(raw.shippingMethods)
			? raw.shippingMethods.map(readShippingMethod)
			: [],
	};
}

function readDescriptionBlock(value: unknown): ProductDescriptionBlock {
	const raw = isRecord(value) ? value : {};
	const imageKey = str(raw.imageKey);
	const block: ProductDescriptionBlock = {
		type: (str(raw.type) || "text") as ProductDescriptionBlock["type"],
	};
	if (str(raw.id)) block.id = str(raw.id);
	if (Array.isArray(raw.runs))
		block.runs = raw.runs as ProductDescriptionBlock["runs"];
	if (str(raw.content)) block.content = str(raw.content);
	if (isRecord(raw.style)) block.style = raw.style;
	if (str(raw.tableJson)) block.tableJson = str(raw.tableJson);
	if (str(raw.listJson)) block.listJson = str(raw.listJson);
	if (str(raw.assetId)) block.assetId = str(raw.assetId);
	if (str(raw.alt)) block.alt = str(raw.alt);
	if (str(raw.width)) block.width = str(raw.width);
	if (str(raw.height)) block.height = str(raw.height);
	if (imageKey) {
		block.imageKey = imageKey;
		block.imageUrl = ossImageUrl(imageKey, "productDetail");
	}
	return block;
}

function readDescription(value: unknown): ProductDescription {
	const raw = isRecord(value) ? value : {};
	return {
		version: "1.0",
		blocks: Array.isArray(raw.blocks)
			? raw.blocks.map(readDescriptionBlock)
			: [],
	};
}

export function readDelegatedProductDetail(
	value: unknown,
): DelegatedProductDetail {
	const raw = isRecord(value) ? value : {};
	return {
		productId: str(raw.productId),
		version: str(raw.version),
		name: str(raw.name),
		status: str(raw.status),
		statusLabel: str(raw.statusLabel),
		purchasable: raw.purchasable === true,
		publicationState: str(raw.publicationState),
		categoryId: str(raw.categoryId),
		categoryName: str(raw.categoryName),
		description: readDescription(raw.description),
		images: Array.isArray(raw.images) ? raw.images.map(readImage) : [],
		origin: str(raw.origin),
		hashtags: strings(raw.hashtags),
		skus: Array.isArray(raw.skus) ? raw.skus.map(readSku) : [],
		priceMin: str(raw.priceMin),
		priceMax: str(raw.priceMax),
		stockQty: str(raw.stockQty),
		salesCount: str(raw.salesCount),
	};
}

function newIdempotencyKey(): string {
	const random =
		typeof crypto !== "undefined" && "randomUUID" in crypto
			? crypto.randomUUID().replace(/-/g, "")
			: `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 12)}`;
	return `adm-${random}`;
}

export interface DelegatedProductEditRepo {
	detail(
		productId: string,
		opts?: { signal?: AbortSignal },
	): Promise<DelegatedProductDetail>;
	update(
		productId: string,
		patch: DelegatedProductPatch,
		meta: DelegatedMutationMeta,
	): Promise<void>;
}

export function createDelegatedProductEditRepo(
	storeId: string,
	fetcher: RepoFetcher = delegatedFetch,
): DelegatedProductEditRepo {
	const root = `/products/${encodeURIComponent(storeId)}`;
	return {
		async detail(productId, opts = {}) {
			const env = await fetcher<unknown>(
				`${root}/${encodeURIComponent(productId)}`,
				{ signal: opts.signal },
			);
			return readDelegatedProductDetail(env.data);
		},

		async update(productId, patch, meta) {
			const body: Record<string, unknown> = {
				expectedVersion: meta.expectedVersion,
				operationReason: meta.operationReason.trim(),
				notifySeller: meta.notifySeller ?? true,
			};
			if (patch.name !== undefined) body.name = patch.name;
			if (patch.categoryId !== undefined) body.categoryId = patch.categoryId;
			if (patch.origin !== undefined) body.origin = patch.origin;
			if (patch.hashtags !== undefined) body.hashtags = patch.hashtags;
			if (patch.description !== undefined) {
				body.description = toDescriptionWireInput(patch.description);
			}
			if (patch.images !== undefined) body.images = patch.images;
			if (patch.skus !== undefined) body.skus = patch.skus;
			await fetcher(`${root}/${encodeURIComponent(productId)}`, {
				method: "PATCH",
				json: body,
				idempotencyKey: newIdempotencyKey(),
			});
		},
	};
}
