import { apiClient } from "./client";

export interface MarketplaceProduct {
	storeId?: string;
	id: string | number;
	imageUrl?: string;
	name?: string;
	priceMax?: string | number;
	priceMin?: string | number;

	listPriceMin?: string | number;
	listPriceMax?: string | number;
	salePriceMin?: string | number;
	salePriceMax?: string | number;

	hashtags?: string[] | Array<{ id?: number | string; name?: string }>;

	categoryId?: string | number;
	categoryName?: string;
	categoryLv2Id?: string | number;
	categoryLv2Name?: string;
	rating?: string | number;
	reviewCount?: string | number;
	sellerName?: string;
	seller?: {
		name?: string;
		storeId?: string | number;
		city?: string;
		district?: string;

		logoUrl?: string;
	};
	skuNames?: string[];
}

function emptyRecords() {
	return { records: [], total: 0, totalPages: 0 };
}

function stringArray(value: unknown): string[] | undefined {
	if (!Array.isArray(value)) return undefined;
	const values = value.filter(
		(v): v is string => typeof v === "string" && v.trim().length > 0,
	);
	return values.length > 0 ? values : undefined;
}

// biome-ignore lint/suspicious/noExplicitAny: Transitional untyped gateway entities require arbitrary property access until OpenAPI codegen lands.
type LooseJson = Record<string, any>;

export interface FetchProductsOptions {
	hashtags?: string[];
	match?: "any" | "all";
	priceMin?: string | number;
	priceMax?: string | number;

	sellerStoreIds?: Array<string | number>;

	followedProductOnly?: boolean;

	followedSellerOnly?: boolean;

	signal?: AbortSignal;

	visitorIp?: string | null;

	strict?: boolean;
}

export async function fetchProducts(
	keyword: string,
	page = 1,
	pageSize = 12,
	categoryId?: string,
	sort?: string,
	options?: FetchProductsOptions,
) {
	const params = new URLSearchParams({
		keyword,
		page: String(page),
		page_size: String(pageSize),
	});
	if (categoryId) params.set("category_id", categoryId);
	if (sort) params.set("sort", sort);
	if (options?.hashtags && options.hashtags.length > 0) {
		params.set("hashtags", options.hashtags.join(","));
	}
	if (options?.match) {
		params.set("match", options.match);
	}
	if (options?.priceMin !== undefined && options.priceMin !== "") {
		params.set("price_min", String(options.priceMin));
	}
	if (options?.priceMax !== undefined && options.priceMax !== "") {
		params.set("price_max", String(options.priceMax));
	}
	if (options?.sellerStoreIds?.length) {
		params.set("store_ids", options.sellerStoreIds.map(String).join(","));
	}
	if (options?.followedProductOnly) {
		params.set("followed_product_only", "true");
	}
	if (options?.followedSellerOnly) {
		params.set("followed_seller_only", "true");
	}
	const query = Object.fromEntries(params);
	const needsAuth = options?.followedProductOnly || options?.followedSellerOnly;
	if (needsAuth) {
		try {
			const envelope = await apiClient.public.get<LooseJson>("/products", {
				query,
				credentials: "include",
				signal: options?.signal,
				visitorIp: options?.visitorIp,
			});
			return envelope ?? { data: { records: [] } };
		} catch {
			return { data: { records: [] } };
		}
	}
	const envelope = await apiClient.public.get<LooseJson>("/products", {
		query,
		credentials: "omit",
		softFail: !options?.strict,
		signal: options?.signal,
		visitorIp: options?.visitorIp,
	});
	if (options?.strict && envelope.data == null) {
		throw new Error("products payload missing");
	}
	return envelope.data != null ? envelope : { code: 0, data: { records: [] } };
}

export async function fetchHotProducts(
	limit: number,
	options?: { signal?: AbortSignal; strict?: boolean },
): Promise<MarketplaceProduct[]> {
	const envelope = await fetchProducts("", 1, limit, undefined, "SALES", {
		signal: options?.signal,
		strict: options?.strict,
	});
	const records = (envelope as { data?: { records?: unknown } } | null)?.data
		?.records;
	return Array.isArray(records) ? (records as MarketplaceProduct[]) : [];
}

function isSellerAccountId(id: string): boolean {
	return /^\d+$/.test(id);
}

export async function fetchSellerProducts(
	id: string,
	page = 1,
	pageSize = 12,
	strict = false,
) {
	if (!isSellerAccountId(id)) return emptyRecords();
	const { data: d } = await apiClient.public.get<LooseJson>(
		`/sellers/${id}/products`,
		{
			query: { page: String(page), page_size: String(pageSize) },
			credentials: "omit",
			...(strict ? { softFailNotFound: true } : { softFail: true }),
		},
	);
	if (!d) return emptyRecords();
	return {
		records: d.records || d.items || [],
		total: d.total || 0,
		totalPages: d.totalPages || Math.ceil((d.total || 0) / pageSize),
	};
}

export async function fetchProduct(sellerId: string, productId: string) {
	void sellerId;
	return fetchPublicProduct(productId);
}

export async function fetchPublicProduct(id: string) {
	const { data } = await apiClient.public.get<LooseJson>(`/products/${id}`, {
		credentials: "omit",
		softFailNotFound: true,
	});
	return data ?? null;
}

export interface SellerStats {
	storeId?: number | string;
	followers?: number;
	rating?: number;
	totalOrders?: number;
	totalProducts?: number;
	totalSales?: number;
}

export async function fetchCategoryTree(strict = false) {
	const { data } = await apiClient.public.get<unknown>("/categories/tree", {
		credentials: "omit",
		softFail: !strict,
	});
	if (strict && data == null) throw new Error("category tree payload missing");
	return data ?? [];
}
