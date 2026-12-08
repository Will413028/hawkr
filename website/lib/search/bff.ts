import type { ProductCard } from "@/lib/catalog/public";

export interface SearchProductsBffResponse {
	items: ProductCard[];
	total: number;
	totalIsLowerBound: boolean;
}

export interface SearchSuggestBffResponse {
	suggestions: string[];
}
