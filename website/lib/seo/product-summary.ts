import type { ProductDetailView } from "@/features/product/detailView";
import {
	codePointLength,
	MIN_STANDALONE_TEXT,
	SEO_DESCRIPTION_MAX,
	truncateSummary,
} from "@/lib/seo/summary-rules";

export const PRODUCT_SEO_DESCRIPTION_MAX = SEO_DESCRIPTION_MAX;

function str(value: string | undefined): string {
	return value?.trim() ?? "";
}

export function productDescriptionText(
	description: ProductDetailView["description"],
): string {
	const parts: string[] = [];
	for (const { block } of description) {
		if (block.case === "paragraph") {
			const text = str(block.value);
			if (text) parts.push(text);
		} else if (block.case === "bulletList") {
			const items = block.value.items.map(str).filter(Boolean);
			if (items.length) parts.push(items.join("、"));
		}
	}
	return parts.join(" ").replace(/\s+/g, " ").trim();
}

export type ProductSummarySource = Pick<
	ProductDetailView,
	"title" | "description" | "categoryTrail"
> & { store?: { name: string } };

function categoryPath(product: ProductSummarySource): string[] {
	const path: string[] = [];
	for (const { name: raw } of product.categoryTrail) {
		const name = str(raw);
		if (name && path[path.length - 1] !== name) path.push(name);
	}
	return path;
}

export function productSeoDescription(product: ProductSummarySource): string {
	const name = str(product.title);
	const body = productDescriptionText(product.description);
	if (codePointLength(body) >= MIN_STANDALONE_TEXT)
		return truncateSummary(body);

	const facts: string[] = [];
	const path = categoryPath(product);
	if (path.length) facts.push(`分類 ${path.join("／")}`);
	const seller = str(product.store?.name);
	if (seller) facts.push(`由 ${seller} 供應`);
	if (body) facts.push(body);

	if (!facts.length) return name;
	return truncateSummary(
		name ? `${name}｜${facts.join("｜")}` : facts.join("｜"),
	);
}
