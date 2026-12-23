import { catalogProductSort } from "@hawkr/ui-text/keys";
import { ProductAvailability, ProductSort } from "@/lib/catalog/public";
import { uiTextFor } from "@/lib/i18n/ui-text";
import {
	getProductPriceDisplay,
	type PriceFields,
} from "@/lib/products/pricing";
import { parseRating, parseReviewCount } from "@/lib/products/rating";
import { readCategory } from "./categoryGroups";
import type { MarketProductItem } from "./types";

export interface ProductRecord extends PriceFields {
	id?: string | number;
	name?: string;

	imageKey?: string;
	imageKeys?: string[];
	seller?: {
		name?: string;
		city?: string;
		storeId?: string | number;
		id?: string | number;

		storeCode?: string | number;

		logoUrl?: string;
	};
	sellerName?: string;
	seller_name?: string;
	storeId?: string | number;
	origin?: string;
	price?: string | number;
	hashtags?: string[] | Array<{ id?: string | number; name?: string }>;

	categoryId?: string | number;
	categoryName?: string;
	categoryLv2Id?: string | number;
	unit?: string;
	skuNames?: string[];
	rating?: string | number;
	reviewCount?: string | number;
	reviews_count?: string | number;
	createdAt?: string | number;
	created_at?: string | number;
	salesCount?: string | number;
	sales_count?: string | number;

	stock?: string | number;

	isFavorited?: boolean;

	favoriteCount?: string | number;
	favorite_count?: string | number;

	isRestockSubscribed?: boolean;
}

export interface CategoryNode {
	id?: string | number;
	name?: string;
	children?: CategoryNode[];
}

export function normaliseHashtags(raw: ProductRecord["hashtags"]): string[] {
	if (!Array.isArray(raw)) return [];
	const out: string[] = [];
	const seen = new Set<string>();
	for (const tag of raw) {
		const name = typeof tag === "string" ? tag : (tag?.name ?? "");
		const trimmed = name.trim();
		if (!trimmed || seen.has(trimmed)) continue;
		seen.add(trimmed);
		out.push(trimmed);
		if (out.length >= 3) break;
	}
	return out;
}

export function readSellerId(product: ProductRecord): string | undefined {
	const raw =
		product?.storeId ?? product?.seller?.storeId ?? product?.seller?.id;
	if (raw === undefined || raw === null) return undefined;
	return String(raw);
}

export function readSellerStoreCode(
	product: ProductRecord,
): string | undefined {
	const raw = String(product?.seller?.storeCode ?? "").trim();
	return raw || undefined;
}

export function readPriceMin(product: ProductRecord): number | undefined {
	const raw = product.priceMin;
	if (raw === undefined || raw === null) return undefined;
	const n = typeof raw === "number" ? raw : Number(raw);
	return Number.isFinite(n) ? n : undefined;
}

export function readPriceMax(product: ProductRecord): number | undefined {
	const raw = product.priceMax;
	if (raw === undefined || raw === null) return undefined;
	const n = typeof raw === "number" ? raw : Number(raw);
	return Number.isFinite(n) ? n : undefined;
}

function readNumeric(
	...candidates: Array<string | number | undefined | null>
): number {
	for (const v of candidates) {
		if (v === undefined || v === null || v === "") continue;
		const n = typeof v === "number" ? v : Number(v);
		if (Number.isFinite(n)) return n;
	}
	return 0;
}

export function mapProduct(
	product: ProductRecord,
	index: number,
): MarketProductItem {
	const id = String(product?.id || index);
	const priceDisplay = getProductPriceDisplay(product);
	const priceValue = readNumeric(
		product.salePriceMin && Number(product.salePriceMin) > 0
			? product.salePriceMin
			: undefined,
		product.priceMin,
		product.listPriceMin,
		product.priceMax,
		product.price,
	);

	return {
		id,
		name: product?.name || "未命名商品",
		image: product?.imageKey || product?.imageKeys?.[0] || "",
		sellerName: product?.seller?.name || product?.sellerName || "Hawkr 選品",
		sellerAvatar: product?.seller?.logoUrl?.trim() || "",
		sellerId: readSellerId(product),
		sellerStoreCode: readSellerStoreCode(product),
		price: priceDisplay.effectiveText || "",
		originalPrice: priceDisplay.originalText,
		isOnSale: priceDisplay.isOnSale,
		...readCategory(product),
		rating: parseRating(product?.rating),
		reviews: parseReviewCount(product?.reviewCount),
		href: `/products/${id}`,
		priceValue,
		salesCount: readNumeric(product.salesCount),
		availability:
			(readStock(product) ?? 1) > 0
				? ProductAvailability.IN_STOCK
				: ProductAvailability.OUT_OF_STOCK,
		isFavorited: Boolean(product?.isFavorited),
		favoriteCount: readFavoriteCount(product),
	};
}

function readStock(product: ProductRecord): number | undefined {
	const raw = product.stock;
	if (raw === undefined || raw === null || raw === "") return undefined;
	const n = typeof raw === "number" ? raw : Number(raw);
	return Number.isFinite(n) ? n : undefined;
}

function readFavoriteCount(product: ProductRecord): number | undefined {
	const raw = product.favoriteCount ?? product.favorite_count;
	if (raw === undefined || raw === null || raw === "") return undefined;
	const n = typeof raw === "number" ? raw : Number(raw);
	return Number.isFinite(n) ? n : undefined;
}

export function findCategoryId(
	categories: CategoryNode[],
	value: string,
): string | undefined {
	for (const category of categories) {
		if (
			category?.id != null &&
			(String(category.id) === value || category?.name === value)
		)
			return String(category.id);
		const children = Array.isArray(category?.children) ? category.children : [];
		const childMatch = findCategoryId(children, value);
		if (childMatch) return childMatch;
	}
	return undefined;
}

export function findCategoryNode(
	categories: CategoryNode[],
	value: string,
): CategoryNode | undefined {
	for (const category of categories) {
		if (
			(category?.id != null && String(category.id) === value) ||
			category?.name === value
		) {
			return category;
		}
		const children = Array.isArray(category?.children) ? category.children : [];
		const childMatch = findCategoryNode(children, value);
		if (childMatch) return childMatch;
	}
	return undefined;
}

export function normaliseCategorySelections(
	categories: CategoryNode[],
	values: string[],
): string[] {
	const out: string[] = [];
	const seen = new Set<string>();
	for (const raw of values) {
		const value = raw.trim();
		if (!value) continue;
		const node = findCategoryNode(categories, value);
		const token = node?.id != null ? String(node.id) : value;
		if (seen.has(token)) continue;
		seen.add(token);
		out.push(token);
	}
	return out;
}

export function mapSort(sort: string): ProductSort | undefined {
	const text = uiTextFor("zh-TW");
	const options = [
		ProductSort.LATEST,
		ProductSort.SALES,
		ProductSort.PRICE_ASC,
		ProductSort.PRICE_DESC,
		ProductSort.RATING,
	];
	return options.find((value) => {
		const message = catalogProductSort(value);
		return message !== undefined && text(message) === sort;
	});
}

export interface MarketFetchParams {
	keyword: string;
	categoryIds?: string[];
	sort?: ProductSort;
	priceMin?: number;
	priceMax?: number;
	hashtags?: string[];
	onSale?: boolean;
	followedStores?: boolean;
}

export const FOLLOW_FETCH_PARAMS: MarketFetchParams = {
	keyword: "",
	followedStores: true,
};
