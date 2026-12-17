import type {
	SellerProduct,
	Sku,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	combinations,
	draftFromProduct,
	toProductInput,
} from "@/features/product-editor/model";
import { minorUnits, minorUnitsOrZero } from "@/lib/money/minor-units";
import type { ProductInput } from "@/lib/products/repo";

export interface SkuPriceEdit {
	price: string;
	compareAt: string;
}

export type SkuPriceEdits = Readonly<Record<string, SkuPriceEdit>>;

const WHOLE_NUMBER = /^\d+$/;

export function initialPriceEdits(product: SellerProduct): SkuPriceEdits {
	return Object.fromEntries(
		product.skus.map((sku) => [
			sku.id,
			{
				price: minorUnitsOrZero(sku.price).toString(),
				compareAt:
					sku.compareAtPrice === undefined
						? ""
						: minorUnits(sku.compareAtPrice).toString(),
			},
		]),
	);
}

export function priceEditsValid(edits: SkuPriceEdits): boolean {
	return Object.values(edits).every(
		(edit) =>
			WHOLE_NUMBER.test(edit.price.trim()) &&
			(edit.compareAt.trim() === "" ||
				WHOLE_NUMBER.test(edit.compareAt.trim())),
	);
}

export function productCurrency(product: SellerProduct): string {
	const code = product.skus.find((s) => s.price)?.price?.currencyCode;
	if (!code) throw new Error("product has no priced SKU");
	return code;
}

export function skuLabel(sku: Sku): string {
	return [sku.option1, sku.option2].filter((v) => v !== "").join(" / ");
}

export function priceUpdateInput(
	product: SellerProduct,
	edits: SkuPriceEdits,
): ProductInput {
	const draft = draftFromProduct(product);
	for (const combo of combinations(draft.axes)) {
		const sku = product.skus.find(
			(s) => s.option1 === combo.option1 && s.option2 === combo.option2,
		);
		const edit = sku ? edits[sku.id] : undefined;
		const current = draft.skus[combo.key];
		if (!edit || !current) continue;
		draft.skus[combo.key] = {
			...current,
			price: edit.price.trim(),
			compareAt: edit.compareAt.trim(),
		};
	}
	return toProductInput(draft, productCurrency(product));
}
