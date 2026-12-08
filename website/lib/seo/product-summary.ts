import {
	codePointLength,
	MIN_STANDALONE_TEXT,
	SEO_DESCRIPTION_MAX,
	truncateSummary,
} from "@/lib/seo/summary-rules";

export const PRODUCT_SEO_DESCRIPTION_MAX = SEO_DESCRIPTION_MAX;

function asRecord(value: unknown): Record<string, unknown> {
	return value && typeof value === "object"
		? (value as Record<string, unknown>)
		: {};
}

function str(value: unknown): string {
	return typeof value === "string" ? value.trim() : "";
}

function runsText(runs: unknown): string {
	if (!Array.isArray(runs)) return "";
	return runs.map((run) => str(asRecord(run).text)).join("");
}

function listItemsText(listJson: unknown): string[] {
	let model: unknown = listJson;
	if (typeof listJson === "string") {
		try {
			model = JSON.parse(listJson);
		} catch {
			return [];
		}
	}
	const items = asRecord(model).items;
	if (!Array.isArray(items)) return [];
	return items
		.map((item) => {
			if (typeof item === "string") return item.trim();
			const record = asRecord(item);
			return runsText(record.runs) || str(record.text) || str(record.content);
		})
		.filter((item) => item.length > 0);
}

export function productDescriptionText(description: unknown): string {
	const blocks = asRecord(description).blocks;
	if (!Array.isArray(blocks)) return "";
	const parts: string[] = [];
	for (const raw of blocks) {
		const block = asRecord(raw);
		if (block.type === "text") {
			const text = runsText(block.runs) || str(block.content);
			if (text) parts.push(text);
		} else if (block.type === "list") {
			const items = listItemsText(block.listJson);
			if (items.length) parts.push(items.join("、"));
		}
	}
	return parts.join(" ").replace(/\s+/g, " ").trim();
}

export interface ProductSummarySource {
	name?: unknown;
	description?: unknown;
	origin?: unknown;
	categoryLv1Name?: unknown;
	categoryLv2Name?: unknown;
	categoryLv3Name?: unknown;

	categoryName?: unknown;
	seller?: { name?: unknown } | null;
}

function categoryPath(product: ProductSummarySource): string[] {
	const path: string[] = [];
	for (const raw of [
		product.categoryLv1Name,
		product.categoryLv2Name,
		product.categoryLv3Name || product.categoryName,
	]) {
		const name = str(raw);
		if (name && path[path.length - 1] !== name) path.push(name);
	}
	return path;
}

export function productSeoDescription(product: ProductSummarySource): string {
	const name = str(product.name);
	const body = productDescriptionText(product.description);
	if (codePointLength(body) >= MIN_STANDALONE_TEXT)
		return truncateSummary(body);

	const facts: string[] = [];
	const origin = str(product.origin);
	if (origin) facts.push(`產地 ${origin}`);
	const path = categoryPath(product);
	if (path.length) facts.push(`分類 ${path.join("／")}`);
	const seller = str(product.seller?.name);
	if (seller) facts.push(`由 ${seller} 供應`);
	if (body) facts.push(body);

	if (!facts.length) return name;
	return truncateSummary(
		name ? `${name}｜${facts.join("｜")}` : facts.join("｜"),
	);
}
