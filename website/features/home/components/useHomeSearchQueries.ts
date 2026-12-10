"use client";

import { useQuery } from "@tanstack/react-query";
import { activeLocale } from "@/lib/intl/active-locale";
import type {
	SearchProductsBffResponse,
	SearchSuggestBffResponse,
} from "@/lib/search/bff";

const STALE_MS = 30_000;
const GC_MS = 5 * 60_000;

export const homeSearchQueryKeys = {
	products: (query: string) =>
		[
			"search",
			"home-popover",
			"related-products",
			{ query, pageSize: 6, locale: activeLocale() },
		] as const,
	suggestions: (query: string) =>
		[
			"search",
			"home-popover",
			"suggestions",
			{ query, locale: activeLocale() },
		] as const,
};

function debounceRequest(ms: number, signal: AbortSignal): Promise<void> {
	return new Promise((resolve, reject) => {
		signal.throwIfAborted();
		const abort = () => {
			clearTimeout(timer);
			reject(signal.reason);
		};
		const timer = setTimeout(() => {
			signal.removeEventListener("abort", abort);
			resolve();
		}, ms);
		signal.addEventListener("abort", abort, { once: true });
	});
}

export function useHomeSearchQueries(open: boolean, requestQuery: string) {
	const query = open ? requestQuery.trim() : "";
	const enabled = open && Boolean(query);
	const suggestions = useQuery({
		queryKey: homeSearchQueryKeys.suggestions(query),
		queryFn: async ({ signal }) => {
			await debounceRequest(250, signal);
			const response = await fetch(
				`/api/public/search/suggest?q=${encodeURIComponent(query)}&locale=${activeLocale()}`,
				{ signal, cache: "no-store" },
			);
			if (!response.ok) throw new Error("suggestions unavailable");
			const data = (await response.json()) as SearchSuggestBffResponse;
			signal.throwIfAborted();
			return Array.isArray(data.suggestions) ? data.suggestions : [];
		},
		enabled,
		staleTime: STALE_MS,
		gcTime: GC_MS,
	});
	const products = useQuery({
		queryKey: homeSearchQueryKeys.products(query),
		queryFn: async ({ signal }) => {
			await debounceRequest(260, signal);
			const response = await fetch(
				`/api/public/search/products?q=${encodeURIComponent(query)}&page_size=6&locale=${activeLocale()}`,
				{ signal, cache: "no-store" },
			);
			if (!response.ok) throw new Error("products unavailable");
			const data = (await response.json()) as SearchProductsBffResponse;
			signal.throwIfAborted();
			return data;
		},
		enabled,
		staleTime: STALE_MS,
		gcTime: GC_MS,
	});
	return { products, suggestions };
}
