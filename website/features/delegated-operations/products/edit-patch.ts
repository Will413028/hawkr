import { WEIGHT_UNIT_LABEL } from "@/lib/codemeta/enums";
import { ossImageUrl } from "@/lib/media/cdn";
import type {
	ProductDescription,
	ProductDescriptionBlock,
} from "@/lib/products/seller-repo";
import type { SellerMutationChange } from "@/lib/seller-data/scope";
import type { DelegatedProductFormDraft } from "./conflict";
import type {
	DelegatedProductDetail,
	DelegatedProductImageInput,
	DelegatedProductPatch,
	DelegatedProductSkuInput,
} from "./repo";

export interface ImageDraft {
	key: string;
	assetId?: string;
	stagedToken?: string;
	previewUrl: string;
}

export interface ProductEditForm extends DelegatedProductFormDraft {
	images: ImageDraft[];
}

export function imageDraftsOf(detail: DelegatedProductDetail): ImageDraft[] {
	return detail.images.map((image) => ({
		key: image.assetId,
		assetId: image.assetId,
		previewUrl: ossImageUrl(image.imageKey, "productDetail"),
	}));
}

const NON_EDITABLE_BLOCK_FIELDS: ReadonlySet<string> = new Set([
	"imageUrl",
	"width",
	"height",
]);

function canonicalValue(value: unknown, drop?: ReadonlySet<string>): unknown {
	if (Array.isArray(value)) return value.map((item) => canonicalValue(item));
	if (value && typeof value === "object") {
		const source = value as Record<string, unknown>;
		const out: Record<string, unknown> = {};
		for (const key of Object.keys(source).sort()) {
			if (drop?.has(key)) continue;
			const inner = source[key];
			if (inner === undefined || inner === null || inner === "") continue;
			out[key] = canonicalValue(inner);
		}
		return out;
	}
	return value;
}

function canonicalBlocks(blocks: readonly ProductDescriptionBlock[]): string {
	return JSON.stringify(
		blocks.map((block) => canonicalValue(block, NON_EDITABLE_BLOCK_FIELDS)),
	);
}

export function sameDescription(
	a: ProductDescription,
	b: ProductDescription,
): boolean {
	return canonicalBlocks(a.blocks) === canonicalBlocks(b.blocks);
}

export function sameImages(
	before: readonly ImageDraft[],
	after: readonly ImageDraft[],
): boolean {
	if (before.length !== after.length) return false;
	return before.every((image, index) => image.key === after[index]?.key);
}

export function toImageInputs(
	images: readonly ImageDraft[],
): DelegatedProductImageInput[] {
	return images.map((image) =>
		image.stagedToken
			? { stagedToken: image.stagedToken }
			: { assetId: image.assetId ?? "" },
	);
}

export function unitText(unit: string): string {
	return WEIGHT_UNIT_LABEL[unit] ?? unit;
}

export function buildProductPatch(
	detail: DelegatedProductDetail,
	form: ProductEditForm,
): DelegatedProductPatch {
	const next: DelegatedProductPatch = {};
	if (form.name.trim() !== detail.name) next.name = form.name.trim();
	if (form.categoryId !== "" && form.categoryId !== detail.categoryId) {
		next.categoryId = form.categoryId;
	}
	if (form.origin.trim() !== detail.origin) next.origin = form.origin.trim();
	if (!sameDescription(detail.description, form.description)) {
		next.description = form.description;
	}
	if (!sameImages(imageDraftsOf(detail), form.images)) {
		next.images = toImageInputs(form.images);
	}
	const skus: DelegatedProductSkuInput[] = [];
	let skusDirty = false;
	for (const sku of detail.skus) {
		const draft = form.skus[sku.skuId];
		const changed: DelegatedProductSkuInput = { skuId: sku.skuId };
		skus.push(changed);
		if (!draft) continue;
		let dirty = false;
		if (draft.spec !== sku.spec) {
			changed.spec = draft.spec;
			dirty = true;
		}
		if (draft.price !== sku.price) {
			changed.price = draft.price;
			dirty = true;
		}
		if (draft.salePrice !== sku.salePrice) {
			changed.salePrice = draft.salePrice;
			dirty = true;
		}
		if (draft.stockQty !== sku.stockQty) {
			changed.stockQty = draft.stockQty;
			dirty = true;
		}
		if (dirty) skusDirty = true;
	}
	if (skusDirty) next.skus = skus;
	return next;
}

export function buildProductChanges(
	detail: DelegatedProductDetail,
	form: ProductEditForm,
	patch: DelegatedProductPatch,
	categoryNameOf: (categoryId: string) => string,
): SellerMutationChange[] {
	const rows: SellerMutationChange[] = [];
	if (patch.name !== undefined) {
		rows.push({ field: "商品名稱", before: detail.name, after: patch.name });
	}
	if (patch.categoryId !== undefined) {
		rows.push({
			field: "商品分類",
			before: detail.categoryName || detail.categoryId,
			after: categoryNameOf(patch.categoryId) || patch.categoryId,
		});
	}
	if (patch.origin !== undefined) {
		rows.push({ field: "產地", before: detail.origin, after: patch.origin });
	}
	if (patch.description !== undefined) {
		rows.push({
			field: "商品描述",
			before: `${detail.description.blocks.length} 個區塊`,
			after: `${form.description.blocks.length} 個區塊`,
		});
	}
	if (patch.images !== undefined) {
		rows.push({
			field: "商品圖片",
			before: `${detail.images.length} 張`,
			after: `${form.images.length} 張`,
		});
	}
	for (const sku of detail.skus) {
		const draft = form.skus[sku.skuId];
		if (!draft) continue;
		const prefix = sku.spec ? `${sku.spec}・` : "";
		if (draft.spec !== sku.spec) {
			rows.push({
				field: `${prefix}規格名稱`,
				before: sku.spec,
				after: draft.spec,
			});
		}
		if (draft.price !== sku.price) {
			rows.push({
				field: `${prefix}售價`,
				before: sku.price,
				after: draft.price,
			});
		}
		if (draft.salePrice !== sku.salePrice) {
			rows.push({
				field: `${prefix}特價`,
				before: sku.salePrice,
				after: draft.salePrice,
			});
		}
		if (draft.stockQty !== sku.stockQty) {
			rows.push({
				field: `${prefix}庫存數量`,
				before: `${sku.stockQty} ${unitText(sku.unit)}`,
				after: `${draft.stockQty} ${unitText(sku.unit)}`,
			});
		}
	}
	return rows;
}
