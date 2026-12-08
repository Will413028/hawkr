import {
	getProductPriceDisplay,
	type PriceFields,
	type ProductPriceDisplay,
} from "@/lib/products/pricing";

export interface ProductRow {
	id: string;
	name: string;
	imageUrl?: string;

	price: ProductPriceDisplay;
}

export function mapProductRecord(
	p: Record<string, unknown>,
): ProductRow | null {
	const idRaw = p.id;
	if (idRaw === undefined || idRaw === null || idRaw === "") return null;
	const str = (v: unknown): string | undefined =>
		typeof v === "string" && v ? v : undefined;
	return {
		id: String(idRaw),
		name: str(p.name) ?? "未命名商品",
		imageUrl: str(p.imageUrl),
		price: getProductPriceDisplay(p as PriceFields),
	};
}

export function mapProductRecords(
	records: Array<Record<string, unknown>>,
): ProductRow[] {
	const out: ProductRow[] = [];
	for (const rec of records) {
		const row = mapProductRecord(rec);
		if (row) out.push(row);
	}
	return out;
}
