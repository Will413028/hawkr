import { apiClient } from "../api/client";

export interface SearchSellerInfo {
	name?: string;

	logoUrl?: string;
	address?: string;
	city?: string;
	district?: string;
	storeId?: number | string;
}

export interface SearchProductHit {
	id: number | string;
	name: string;

	imageKey?: string;
	imageKeys?: string[];
	price?: string;
	original_price?: string;

	priceMin?: string;
	priceMax?: string;
	rating?: number;
	sellerName?: string;
	seller?: SearchSellerInfo;
	storeId?: number | string;
	categoryId?: number | string;
	categoryName?: string;
	origin?: string;
	stock?: number;
	sales?: number;
}

export interface SearchSuggestion {
	keyword: string;
	count?: number;
	category?: string;
}

async function publicGet<T>(
	path: string,
	init?: {
		next?: { revalidate?: number };
		signal?: AbortSignal;
		strict?: boolean;

		visitorIp?: string | null;
	},
): Promise<T | null> {
	try {
		const { data } = await apiClient.public.get<T>(path, {
			next: init?.next,
			signal: init?.signal,
			visitorIp: init?.visitorIp,
			credentials: "omit",
			throwOnHttpError: init?.strict,
			throwOnEnvelopeError: init?.strict,
		});
		if (init?.strict && data == null) throw new Error("public payload missing");
		return data ?? null;
	} catch (error) {
		if (init?.strict) throw error;
		return null;
	}
}

export async function searchProducts({
	q,
	categoryId,
	priceMin,
	priceMax,
	sortBy,
	sortOrder,
	page = 1,
	pageSize = 20,
	visitorIp,
	signal,
	strict = false,
}: {
	q: string;
	categoryId?: number | string;
	priceMin?: number;
	priceMax?: number;
	sortBy?: string;
	sortOrder?: "asc" | "desc" | string;
	page?: number;
	pageSize?: number;

	visitorIp?: string | null;

	signal?: AbortSignal;
	strict?: boolean;
}): Promise<{ records: SearchProductHit[]; total: number }> {
	if (!q.trim()) return { records: [], total: 0 };
	const qs = new URLSearchParams({
		q,
		page: String(page),
		page_size: String(pageSize),
	});
	if (categoryId) qs.set("category_id", String(categoryId));
	if (priceMin != null) qs.set("price_min", String(priceMin));
	if (priceMax != null) qs.set("price_max", String(priceMax));
	if (sortBy) qs.set("sort_by", sortBy);
	if (sortOrder) qs.set("sort_order", sortOrder);
	const data = await publicGet<{
		records?: SearchProductHit[];
		total?: string;
	}>(`/public/search/products?${qs}`, { visitorIp, signal, strict });
	return {
		records: data?.records ?? [],
		total: Number(data?.total ?? 0),
	};
}

export async function fetchSuggestions(
	q: string,

	visitorIp?: string | null,

	options?: { strict?: boolean; signal?: AbortSignal },
): Promise<SearchSuggestion[]> {
	if (!q.trim()) return [];
	const data = await publicGet<unknown>(
		`/public/search/suggest?q=${encodeURIComponent(q)}`,
		{ visitorIp, ...options },
	);
	const raw: unknown[] = Array.isArray(data)
		? data
		: ((data as { suggestions?: unknown[] })?.suggestions ?? []);
	const seen = new Set<string>();
	const out: SearchSuggestion[] = [];
	for (const item of raw) {
		const keyword =
			typeof item === "string"
				? item
				: typeof (item as SearchSuggestion)?.keyword === "string"
					? (item as SearchSuggestion).keyword
					: "";
		const trimmed = keyword.trim();
		if (!trimmed || seen.has(trimmed)) continue;
		seen.add(trimmed);
		out.push(
			typeof item === "string"
				? { keyword: trimmed }
				: { ...(item as SearchSuggestion), keyword: trimmed },
		);
	}
	return out;
}

export interface SearchHashtagHit {
	name: string;
	label?: string;
	postCount: number;
	latestPostAt?: number;
}

export interface PopularHashtagHit {
	name: string;
	label: string;
	count: number;
}

interface PopularHashtagRecord {
	hashtag?: string;
	count?: string;
}

export async function fetchPopularHashtags(options?: {
	startFrom?: string;
	endTo?: string;
	limit?: number;

	strict?: boolean;
}): Promise<PopularHashtagHit[]> {
	const qs = new URLSearchParams();
	if (options?.startFrom) qs.set("startFrom", options.startFrom);
	if (options?.endTo) qs.set("endTo", options.endTo);
	if (options?.limit != null) qs.set("limit", String(options.limit));
	const path = qs.toString()
		? `/public/hashtags/popular?${qs}`
		: "/public/hashtags/popular";
	const data = await publicGet<{ records?: PopularHashtagRecord[] }>(path, {
		strict: options?.strict,
	});
	const records = data?.records ?? [];
	return records.flatMap((tag) => {
		if (!tag.hashtag) return [];
		return {
			name: tag.hashtag,
			label: `#${tag.hashtag}`,
			count: Number(tag.count ?? 0),
		};
	});
}

export async function searchHashtags(q: string): Promise<SearchHashtagHit[]> {
	const keyword = q.trim().replace(/^#+/, "").toLowerCase();
	const popular = await fetchPopularHashtags({
		limit: keyword ? 40 : 10,
	});
	const matched = keyword
		? popular.filter((tag) => tag.name.toLowerCase().includes(keyword))
		: popular;
	return matched.map((tag) => ({
		name: tag.name,
		label: tag.label,
		postCount: tag.count,
	}));
}
