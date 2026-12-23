import { catalogProductSort } from "@hawkr/ui-text/keys";
import type { AppliedChip } from "@/features/market/components/AppliedFilters";
import type { SidebarHashtagLink } from "@/features/market/products/MarketProductsListLayout";
import { ProductSort } from "@/lib/catalog/public";
import { optionalText, uiTextFor } from "@/lib/i18n/ui-text";
import {
	type CategoryNode,
	FOLLOW_FETCH_PARAMS,
	findCategoryId,
	findCategoryNode,
	type MarketFetchParams,
	mapSort,
	normaliseCategorySelections,
} from "@/lib/market/listFilters";
import { formatPriceFilterRange } from "@/lib/market/price-filter-currency";

const SORT_OPTIONS: Array<{ value: string; sort: ProductSort }> = [
	{ value: "推薦", sort: ProductSort.RELEVANCE },
	{ value: "最新上架", sort: ProductSort.LATEST },
	{ value: "銷量最高", sort: ProductSort.SALES },
	{ value: "價格低到高", sort: ProductSort.PRICE_ASC },
	{ value: "價格高到低", sort: ProductSort.PRICE_DESC },
	{ value: "評分最高", sort: ProductSort.RATING },
];

export interface MarketListParams {
	q?: string;

	category?: string;
	categories?: string;
	priceMin?: string;
	priceMax?: string;
	hashtags?: string;
	onSale?: string;
	sort?: string;
	tab?: string;
}

export interface MarketListData {
	categoryList: CategoryNode[];
	trendingHashtags: Array<{ name: string; label?: string }>;
}

export interface MarketListView {
	currentCategories: string[];
	currentPriceMin: string;
	currentPriceMax: string;
	currentHashtags: string[];
	currentOnSale: boolean;
	currentSort: string;
	currentQuery: string;
	currentTab: "recommend" | "follow" | "nearby";
	isFollowTab: boolean;
	fetchParams: MarketFetchParams;
	hasActiveFilters: boolean;
	appliedChips: AppliedChip[];
	clearAllHref: string;
	sortLinks: Array<{ value: string; label: string; href: string }>;
	hashtagLinks: SidebarHashtagLink[];
}

function readCsv(value: string | undefined): string[] {
	return value
		? value
				.split(",")
				.map((v) => v.trim())
				.filter(Boolean)
		: [];
}

function findCategoryParentName(
	nodes: CategoryNode[],
	value: string,
	parent: string | null = null,
): string | null {
	for (const node of nodes) {
		if ((node?.id != null && String(node.id) === value) || node?.name === value)
			return parent;
		const children = Array.isArray(node?.children) ? node.children : [];
		const match = findCategoryParentName(children, value, node?.name ?? null);
		if (match !== null) return match;
	}
	return null;
}

export function deriveMarketListView(
	params: MarketListParams,
	data: MarketListData,
): MarketListView {
	const { categoryList, trendingHashtags } = data;

	const requestedCategories: string[] = (() => {
		const list: string[] = [];
		const seen = new Set<string>();
		const push = (name: string) => {
			const trimmed = name.trim();
			if (!trimmed || seen.has(trimmed)) return;
			seen.add(trimmed);
			list.push(trimmed);
		};
		if (params.category) push(params.category);
		if (params.categories) {
			for (const name of params.categories.split(",")) push(name);
		}
		return list;
	})();
	const currentPriceMin = params.priceMin ?? "";
	const currentPriceMax = params.priceMax ?? "";
	const currentHashtags = readCsv(params.hashtags);
	const currentOnSale = params.onSale === "1";
	const currentSort = params.sort ?? "推薦";
	const currentQuery = params.q ?? "";
	const rawTab = (params.tab ?? "").toLowerCase();
	const currentTab: "recommend" | "follow" | "nearby" =
		rawTab === "follow" || rawTab === "nearby" ? rawTab : "recommend";
	const isFollowTab = currentTab === "follow";

	const buildHref = (overrides: Record<string, string | undefined>) => {
		const next = new URLSearchParams();
		const merged = { ...params, ...overrides } as Record<
			string,
			string | undefined
		>;
		for (const [k, v] of Object.entries(merged)) {
			if (v !== undefined && v !== "") next.set(k, v);
		}
		const qs = next.toString();
		return qs ? `/market/products?${qs}` : "/market/products";
	};

	const toggleHashtagHref = (tag: string) => {
		const has = currentHashtags.includes(tag);
		const next = has
			? currentHashtags.filter((t) => t !== tag)
			: [...currentHashtags, tag];
		return buildHref({ hashtags: next.length ? next.join(",") : undefined });
	};

	const currentCategories = normaliseCategorySelections(
		categoryList,
		requestedCategories,
	);
	const hasActiveFilters = Boolean(
		currentCategories.length ||
			currentPriceMin ||
			currentPriceMax ||
			currentHashtags.length ||
			currentOnSale ||
			currentQuery,
	);
	const categoryIds: string[] = [];
	for (const token of currentCategories) {
		const id = findCategoryId(categoryList, token);
		if (id && !categoryIds.includes(id)) categoryIds.push(id);
	}
	const categoryParentByToken = new Map<string, string | null>();
	for (const token of currentCategories) {
		categoryParentByToken.set(
			token,
			findCategoryParentName(categoryList, token),
		);
	}
	const removeCategoryHref = (token: string) => {
		const remaining = currentCategories.filter((c) => c !== token);
		return buildHref({
			category: undefined,
			categories: remaining.length ? remaining.join(",") : undefined,
		});
	};
	const priceMinNum = currentPriceMin ? Number(currentPriceMin) : undefined;
	const priceMaxNum = currentPriceMax ? Number(currentPriceMax) : undefined;
	const priceMinNumOpt =
		priceMinNum !== undefined &&
		Number.isSafeInteger(priceMinNum) &&
		priceMinNum >= 0
			? priceMinNum
			: undefined;
	const priceMaxNumOpt =
		priceMaxNum !== undefined &&
		Number.isSafeInteger(priceMaxNum) &&
		priceMaxNum >= 0
			? priceMaxNum
			: undefined;
	const fetchParams: MarketFetchParams = isFollowTab
		? FOLLOW_FETCH_PARAMS
		: {
				keyword: currentQuery,
				...(categoryIds.length ? { categoryIds } : {}),
				sort: mapSort(currentSort),
				priceMin: priceMinNumOpt,
				priceMax: priceMaxNumOpt,
				hashtags: currentHashtags.length ? currentHashtags : undefined,
				...(currentOnSale ? { onSale: true } : {}),
			};

	const hashtagLinks: SidebarHashtagLink[] = trendingHashtags.map((tag) => ({
		name: tag.name,
		label: tag.label || `#${tag.name}`,
		href: toggleHashtagHref(tag.name),
		active: currentHashtags.includes(tag.name),
	}));

	const appliedChips: AppliedChip[] = [];
	if (currentQuery) {
		appliedChips.push({
			key: "keyword",
			kind: "keyword",
			label: "關鍵字",
			value: currentQuery,
			href: buildHref({ q: undefined }),
			ariaLabel: `移除關鍵字 ${currentQuery}`,
		});
	}
	for (const token of currentCategories) {
		const node = findCategoryNode(categoryList, token);
		const name = node?.name ?? token;
		const parent = categoryParentByToken.get(token) ?? null;
		appliedChips.push({
			key: `cat-${token}`,
			kind: "category",
			label: "分類",
			value: name,
			crumb: parent ?? undefined,
			href: removeCategoryHref(token),
			ariaLabel: `移除分類 ${parent ? `${parent} > ${name}` : name}`,
		});
	}
	if (currentPriceMin || currentPriceMax) {
		const priceRange = {
			min: currentPriceMin,
			max: currentPriceMax,
			noMax: "不限",
		};
		appliedChips.push({
			key: "price",
			kind: "price",
			label: "價格",
			value: formatPriceFilterRange(priceRange, ""),
			priceRange,
			href: buildHref({ priceMin: undefined, priceMax: undefined }),
			ariaLabel: "移除價格範圍",
		});
	}
	if (currentOnSale) {
		appliedChips.push({
			key: "onSale",
			kind: "onSale",
			href: buildHref({ onSale: undefined }),
		});
	}
	for (const tag of currentHashtags) {
		appliedChips.push({
			key: `hashtag-${tag}`,
			kind: "hashtag",
			value: tag,
			href: toggleHashtagHref(tag),
			ariaLabel: `移除標籤 ${tag}`,
		});
	}
	const clearAllHref = (() => {
		const next = new URLSearchParams();
		if (currentSort !== "推薦") next.set("sort", currentSort);
		if (currentTab !== "recommend") next.set("tab", currentTab);
		const qs = next.toString();
		return qs ? `/market/products?${qs}` : "/market/products";
	})();

	const text = uiTextFor("zh-TW");
	const sortLinks = SORT_OPTIONS.flatMap((opt) => {
		const label = optionalText(text, catalogProductSort(opt.sort));
		if (!label) return [];
		return [
			{
				value: opt.value,
				label,
				href: buildHref({ sort: opt.value === "推薦" ? undefined : opt.value }),
			},
		];
	});

	return {
		currentCategories,
		currentPriceMin,
		currentPriceMax,
		currentHashtags,
		currentOnSale,
		currentSort,
		currentQuery,
		currentTab,
		isFollowTab,
		fetchParams,
		hasActiveFilters,
		appliedChips,
		clearAllHref,
		sortLinks,
		hashtagLinks,
	};
}
