import type { ProductCard } from "@/lib/catalog/public";

export interface SearchProductsBffResponse {
	items: ProductCard[];
	total: number;
	totalIsLowerBound: boolean;
}

export interface SearchSuggestBffResponse {
	suggestions: string[];
}

export const SEARCH_QUERY_MAX_RUNES = 100;

export function clampSearchQuery(raw: string): string {
	return Array.from(raw.trim())
		.slice(0, SEARCH_QUERY_MAX_RUNES)
		.join("")
		.trim();
}
