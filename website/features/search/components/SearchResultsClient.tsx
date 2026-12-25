"use client";

import { useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import { ProductGridSkeleton } from "@/components/shared/RouteLoadingSkeleton";
import { Button } from "@/components/ui";
import MarketProductCard from "@/features/market/components/MarketProductCard";
import AssistantEntryLink from "@/features/procurement-assistant/AssistantEntryLink";
import { HAWKR_AGENT_ENABLED } from "@/features/procurement-assistant/availability";
import {
	type ProductSearchPage,
	ProductSort,
	searchProducts,
} from "@/lib/catalog/public";
import { activeLocale } from "@/lib/intl/active-locale";
import { productCardToItem } from "@/lib/market/productItem";
import { clampSearchQuery } from "@/lib/search/bff";

const sortOptions: Array<{ value: string; label: string }> = [
	{ value: "推薦", label: "推薦" },
	{ value: "最新上架", label: "最新上架" },
	{ value: "銷量最高", label: "銷量最高" },
	{ value: "價格低到高", label: "價格低到高" },
	{ value: "價格高到低", label: "價格高到低" },
];

const PAGE_SIZE = 16;

function searchSortOf(label: string): ProductSort {
	switch (label) {
		case "最新上架":
			return ProductSort.LATEST;
		case "銷量最高":
			return ProductSort.SALES;
		case "價格低到高":
			return ProductSort.PRICE_ASC;
		case "價格高到低":
			return ProductSort.PRICE_DESC;
		default:
			return ProductSort.RELEVANCE;
	}
}

function buildSearchSortHref(query: string, sort: string): string {
	const next = new URLSearchParams();
	if (query) next.set("q", query);
	if (sort !== "推薦") next.set("sort", sort);
	const qs = next.toString();
	return qs ? `/search?${qs}` : "/search";
}

export default function SearchResultsClient({
	query,
	sort,
}: {
	query: string;
	sort: string;
}) {
	const te = useTranslations("errors.discovery");
	const { data, isPending, isError, isFetching, isPlaceholderData, refetch } =
		useQuery<ProductSearchPage>({
			queryKey: ["search", "products", query, sort, activeLocale()],
			queryFn: ({ signal }) =>
				searchProducts(
					{
						query: clampSearchQuery(query),
						sort: searchSortOf(sort),
						pageSize: PAGE_SIZE,
					},
					{ signal },
				),
			placeholderData: (previous, previousQuery) =>
				previousQuery?.queryKey[2] === query ? previous : undefined,
			staleTime: 30_000,
			gcTime: 5 * 60 * 1000,
			enabled: Boolean(query),
		});

	const total = data?.total ?? 0;
	const totalIsLowerBound = data?.totalIsLowerBound ?? false;
	const products = data?.items ?? [];
	const initialError = isError && data === undefined;
	const refreshError = isError && data !== undefined;
	const showEmpty =
		!isPending &&
		data !== undefined &&
		!isPlaceholderData &&
		products.length === 0;

	return (
		<section
			className="w-[min(1440px,calc(100%-48px))] mx-auto max-md:w-[min(100%-28px,680px)] pt-4"
			aria-label="搜尋結果"
			aria-busy={isFetching}
		>
			<div className="flex flex-wrap gap-4 items-center justify-between px-[18px] py-3.5 mb-[18px] bg-[var(--surface-card,rgba(255,255,255,0.8))] border border-[var(--border-soft,rgb(var(--color-ink-950-rgb)/0.08))] rounded-2xl shadow-xs dark:bg-white/4 dark:border-[rgba(245,222,165,0.14)]">
				<div className="text-[0.9375rem] text-[var(--ink-body)]">
					「
					<strong className="text-[var(--ink-heading)] font-bold">
						{query}
					</strong>
					」
					{initialError ? (
						<span>{te("resultsUnavailable")}</span>
					) : isPending ? (
						<span role="status"> 正在搜尋商品…</span>
					) : isFetching ? (
						<span role="status">
							{isPlaceholderData ? " 正在更新排序…" : " 正在更新搜尋結果…"}
						</span>
					) : (
						<>
							找到{" "}
							<strong className="text-[var(--ink-heading)] font-bold">
								{total}
								{totalIsLowerBound ? "+" : ""}
							</strong>{" "}
							件商品
						</>
					)}
				</div>
				<nav className="market-list-main__sort flex!" aria-label="排序">
					<span aria-hidden="true">排序：</span>
					{sortOptions.map((opt) => (
						<Link
							key={opt.value}
							className="max-[840px]:inline-flex max-[840px]:min-h-11 max-[840px]:items-center"
							href={buildSearchSortHref(query, opt.value)}
							scroll={false}
							data-active={opt.value === sort}
							aria-current={opt.value === sort ? "page" : undefined}
						>
							{opt.label}
						</Link>
					))}
				</nav>
			</div>

			{refreshError ? (
				<div
					role="alert"
					className="mb-4 flex flex-wrap items-center gap-3 text-sm text-hk-muted"
				>
					<p className="m-0">{te("resultsStale")}</p>
					<Button disabled={isFetching} onClick={() => void refetch()}>
						重新載入搜尋結果
					</Button>
				</div>
			) : null}
			{initialError ? (
				<div
					className="grid justify-items-center gap-4 px-6 py-[60px] text-center rounded-2xl bg-[var(--surface-card,rgba(255,255,255,0.7))] border border-dashed border-[var(--border-soft,rgb(var(--color-ink-950-rgb)/0.12))] text-[var(--ink-soft)] dark:bg-white/4 dark:border-[rgba(245,222,165,0.18)]"
					role="alert"
				>
					<div>
						<strong className="text-[var(--ink-heading)]">
							{te("resultsFailed")}
						</strong>
						<p className="mt-2 mb-0 text-[0.9375rem]">
							{te("resultsFailedHint")}
						</p>
					</div>
					<Button disabled={isFetching} onClick={() => void refetch()}>
						重新載入搜尋結果
					</Button>
				</div>
			) : products.length > 0 ? (
				<div className="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-5 max-[680px]:grid-cols-2 max-[680px]:gap-3">
					{products.map((card, index) => {
						const item = productCardToItem(card);
						return (
							<MarketProductCard
								key={item.id}
								product={item}
								priority={index === 0}
								imageLoading={index < 4 ? "eager" : "lazy"}
							/>
						);
					})}
				</div>
			) : showEmpty ? (
				<div
					data-search-empty
					className="grid justify-items-center gap-5 px-6 py-[60px] text-center rounded-2xl bg-[var(--surface-card,rgba(255,255,255,0.7))] border border-dashed border-[var(--border-soft,rgb(var(--color-ink-950-rgb)/0.12))] text-[var(--ink-soft)] dark:bg-white/4 dark:border-[rgba(245,222,165,0.18)]"
				>
					<p className="m-0 text-[0.9375rem]">
						沒有找到「{query}」的商品，試試別的關鍵字或熱門搜尋。
					</p>
					{HAWKR_AGENT_ENABLED ? (
						<AssistantEntryLink
							variant="page"
							query={query}
							source="search-empty"
							className="w-full max-w-[560px]"
						/>
					) : null}
				</div>
			) : (
				<ProductGridSkeleton variant="search" announce={false} />
			)}
		</section>
	);
}
