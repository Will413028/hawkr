"use client";

import { formatMoney } from "@hawkr/api/proto/money";
import { useTranslations } from "next-intl";
import * as React from "react";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import type { StoryItem } from "@/features/feed/components/StoryRail";
import AppliedFilters, {
	type AppliedChip,
} from "@/features/market/components/AppliedFilters";
import CategoryFilterPopover from "@/features/market/components/CategoryFilterPopover";
import MarketClientShell from "@/features/market/components/MarketClientShell";
import MarketProductsList, {
	type MarketProductItem,
} from "@/features/market/components/MarketProductsList";
import OnSaleFilter from "@/features/market/components/OnSaleFilter";
import type { ListTotal, ProductFilterOptions } from "@/lib/catalog/public";
import { useProductFilterOptions } from "@/lib/hooks/useProductFilterOptions";
import { useLocalizedHref } from "@/lib/intl/use-router";
import type { CategoryNode, MarketFetchParams } from "@/lib/market/listFilters";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

export interface SidebarHashtagLink {
	name: string;
	label: string;
	href: string;
	active: boolean;
}

export interface MarketProductsListLayoutProps {
	categories: CategoryNode[];
	sellerStories: StoryItem[];

	currentCategories: string[];
	currentPriceMin: string;
	currentPriceMax: string;
	currentHashtags: string[];
	currentOnSale: boolean;
	currentSort: string;
	currentQuery: string;
	currentTab: "recommend" | "follow" | "nearby";
	fetchParams?: MarketFetchParams;
	pageSize?: number;

	appliedChips: AppliedChip[];
	clearAllHref: string;
	sortLinks: Array<{ value: string; label: string; href: string }>;
	hashtagLinks: SidebarHashtagLink[];

	products?: MarketProductItem[];
	initialDone?: boolean;
	initialNextPageToken?: string;
	initialTotal?: ListTotal;

	seedInitialData?: boolean;
	hasActiveFilters?: boolean;
	productGrid?: React.ReactNode;

	previewMode?: boolean;
}

export default function MarketProductsListLayout({
	categories,
	sellerStories,
	currentCategories,
	currentPriceMin,
	currentPriceMax,
	currentHashtags,
	currentOnSale,
	currentSort,
	currentQuery,
	currentTab,
	fetchParams,
	pageSize,
	appliedChips,
	clearAllHref,
	sortLinks,
	hashtagLinks,
	products,
	initialDone,
	initialNextPageToken,
	initialTotal,
	seedInitialData = true,
	hasActiveFilters = false,
	productGrid,
	previewMode = false,
}: MarketProductsListLayoutProps) {
	const options = useProductFilterOptions(
		previewMode ? undefined : fetchParams,
	);
	const sidebar = (
		<>
			<AppliedFilters chips={appliedChips} clearAllHref={clearAllHref} />

			<CategoryFilterPopover
				tree={categories}
				selected={currentCategories}
				counts={options?.categoryCounts}
				total={options?.total}
			/>

			<OnSaleFilter checked={currentOnSale} count={options?.onSaleCount} />

			<details open className="market-list-sidebar__section">
				<summary>價格範圍</summary>
				<PriceRangeForm
					currentCategories={currentCategories}
					currentPriceMin={currentPriceMin}
					currentPriceMax={currentPriceMax}
					currentHashtags={currentHashtags}
					currentOnSale={currentOnSale}
					currentSort={currentSort}
					currentQuery={currentQuery}
					currentTab={currentTab}
					minPrice={options?.minPrice}
					maxPrice={options?.maxPrice}
				/>
			</details>

			{hashtagLinks.length > 0 ? (
				<details open className="market-list-sidebar__section">
					<summary>熱門 hashtag</summary>
					<div className="market-list-sidebar__hashtags">
						{hashtagLinks.map((tag) => (
							<Link
								key={tag.name}
								href={tag.href}
								scroll={false}
								className="market-list-sidebar__hashtag"
								data-active={tag.active}
								aria-pressed={tag.active}
							>
								{tag.label}
							</Link>
						))}
					</div>
				</details>
			) : null}
		</>
	);

	const resolvedProductGrid =
		productGrid ??
		(products && fetchParams && pageSize && initialDone !== undefined ? (
			<MarketProductsList
				products={products}
				sortLinks={sortLinks}
				currentSort={currentSort}
				isFollowMode={currentTab === "follow"}
				hasActiveFilters={hasActiveFilters}
				fetchParams={fetchParams}
				pageSize={pageSize}
				initialDone={initialDone}
				initialNextPageToken={initialNextPageToken}
				initialTotal={initialTotal}
				seedInitialData={seedInitialData}
			/>
		) : null);

	return (
		<MarketClientShell
			stories={sellerStories}
			sidebar={sidebar}
			currentTab={currentTab}
			fetchParams={fetchParams}
			pageSize={pageSize}
			previewMode={previewMode}
			productGrid={resolvedProductGrid}
			sortLinks={sortLinks}
			currentSort={currentSort}
		/>
	);
}

type PriceRangeFormProps = Pick<
	MarketProductsListLayoutProps,
	| "currentCategories"
	| "currentPriceMin"
	| "currentPriceMax"
	| "currentHashtags"
	| "currentOnSale"
	| "currentSort"
	| "currentQuery"
	| "currentTab"
> &
	Pick<Partial<ProductFilterOptions>, "minPrice" | "maxPrice">;

function PriceRangeForm({
	currentCategories,
	currentPriceMin,
	currentPriceMax,
	currentHashtags,
	currentOnSale,
	currentSort,
	currentQuery,
	currentTab,
	minPrice,
	maxPrice,
}: PriceRangeFormProps) {
	const t = useTranslations("market.filters");
	const te = useTranslations("errors.discovery");
	const router = useObservedRouter("market_products_list");
	const action = useLocalizedHref("/market/products");
	const [minimum, setMinimum] = React.useState(currentPriceMin);
	const [maximum, setMaximum] = React.useState(currentPriceMax);
	const [isPending, startTransition] = React.useTransition();
	const maximumRef = React.useRef<HTMLInputElement>(null);

	React.useEffect(() => {
		setMinimum(currentPriceMin);
		setMaximum(currentPriceMax);
		maximumRef.current?.setCustomValidity("");
	}, [currentPriceMax, currentPriceMin]);

	const handleSubmit = React.useCallback(
		(event: React.FormEvent<HTMLFormElement>) => {
			event.preventDefault();
			const min = minimum.trim();
			const max = maximum.trim();
			const invalidRange = min && max && Number(min) > Number(max);
			maximumRef.current?.setCustomValidity(
				invalidRange ? te("priceRange") : "",
			);
			if (invalidRange) {
				maximumRef.current?.reportValidity();
				return;
			}

			const next = new URLSearchParams();
			if (currentCategories.length)
				next.set("categories", currentCategories.join(","));
			if (currentHashtags.length)
				next.set("hashtags", currentHashtags.join(","));
			if (currentOnSale) next.set("onSale", "1");
			if (currentSort !== "推薦") next.set("sort", currentSort);
			if (currentQuery) next.set("q", currentQuery);
			if (currentTab !== "recommend") next.set("tab", currentTab);
			if (min) next.set("priceMin", min);
			if (max) next.set("priceMax", max);
			const search = next.toString();

			startTransition(() => {
				router.push(
					search ? `/market/products?${search}` : "/market/products",
					{ scroll: false },
				);
			});
		},
		[
			currentCategories,
			currentHashtags,
			currentOnSale,
			currentQuery,
			currentSort,
			currentTab,
			maximum,
			minimum,
			router,
			te,
		],
	);

	return (
		<form
			className="market-list-sidebar__price"
			action={action}
			onSubmit={handleSubmit}
			aria-busy={isPending}
		>
			{currentCategories.length ? (
				<input
					type="hidden"
					name="categories"
					value={currentCategories.join(",")}
				/>
			) : null}
			{currentHashtags.length ? (
				<input
					type="hidden"
					name="hashtags"
					value={currentHashtags.join(",")}
				/>
			) : null}
			{currentOnSale ? <input type="hidden" name="onSale" value="1" /> : null}
			{currentSort !== "推薦" ? (
				<input type="hidden" name="sort" value={currentSort} />
			) : null}
			{currentQuery ? (
				<input type="hidden" name="q" value={currentQuery} />
			) : null}
			{currentTab !== "recommend" ? (
				<input type="hidden" name="tab" value={currentTab} />
			) : null}
			<div className="market-list-sidebar__price-fields">
				<div className="market-list-sidebar__price-field">
					<label htmlFor="price-min">最低價</label>
					<div className="market-list-sidebar__price-input">
						<span aria-hidden="true">NT$</span>
						<input
							id="price-min"
							type="number"
							name="priceMin"
							data-slot="control"
							inputMode="numeric"
							min={0}
							placeholder="不限"
							value={minimum}
							onChange={(event) => {
								maximumRef.current?.setCustomValidity("");
								setMinimum(event.currentTarget.value);
							}}
						/>
					</div>
				</div>
				<span
					className="market-list-sidebar__price-separator"
					aria-hidden="true"
				>
					–
				</span>
				<div className="market-list-sidebar__price-field">
					<label htmlFor="price-max">最高價</label>
					<div className="market-list-sidebar__price-input">
						<span aria-hidden="true">NT$</span>
						<input
							ref={maximumRef}
							id="price-max"
							type="number"
							name="priceMax"
							data-slot="control"
							inputMode="numeric"
							min={0}
							placeholder="不限"
							value={maximum}
							onChange={(event) => {
								maximumRef.current?.setCustomValidity("");
								setMaximum(event.currentTarget.value);
							}}
						/>
					</div>
				</div>
			</div>
			{minPrice && maxPrice ? (
				<p className="m-0 text-xs text-hk-muted tabular-nums">
					{t("priceRange", {
						min: formatMoney(minPrice),
						max: formatMoney(maxPrice),
					})}
				</p>
			) : null}
			<Button
				type="submit"
				disabled={isPending}
				isLoading={isPending}
				loadingLabel="套用價格範圍中…"
				fullWidth
			>
				套用
			</Button>
		</form>
	);
}
