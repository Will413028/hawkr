"use client";

import type {
	ProductStatus,
	SellerProductSummary,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { catalogProductStatus } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { ScrollableTableRegion } from "@/components/shared/ScrollableTableRegion";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { downloadCsv } from "@/lib/csv/export";
import {
	useInvalidateSellerProducts,
	useMyProductCount,
	useMyProducts,
} from "@/lib/hooks/useSellerProducts";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { SellerEmptyState } from "../components/SellerEmptyState";
import {
	SellerMobileDisclosureIcon,
	SellerMobileDisclosureList,
	type SellerMobileDisclosureSummary,
} from "../components/SellerMobileDisclosureList";
import { SellerInventorySkeletonRows } from "../components/SellerPageSkeletons";
import { SummaryStatCard } from "../components/SummaryStatCard";
import { actionFailure } from "../products/productActions";
import { productRoutes } from "../products/productRoutes";
import {
	productRowActionHint,
	productRowActionLabel,
} from "../products/productsCapabilityCopy";
import { buildInventoryFilter } from "./inventoryFilter";
import {
	type InventoryFilter,
	normalizeInventoryFilter,
	useSellerInventoryUiStore,
} from "./inventoryUiStore";
import SkuStockPanel from "./SkuStockPanel";

const PAGE_SIZE = 50;
const SEARCH_DEBOUNCE_MS = 300;

function useDebounced<T>(value: T, delayMs: number): T {
	const [debounced, setDebounced] = React.useState(value);
	React.useEffect(() => {
		const id = window.setTimeout(() => setDebounced(value), delayMs);
		return () => window.clearTimeout(id);
	}, [value, delayMs]);
	return debounced;
}

export default function InventoryPage() {
	const t = useTranslations("sellerCenter.inventory");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const scope = useSellerDataScope();
	const routes = React.useMemo(() => productRoutes(scope), [scope]);
	const canWrite = scope.hasCapability(Capability.PRODUCTS_WRITE);
	const invalidateSellerProducts = useInvalidateSellerProducts();
	const filter = useSellerInventoryUiStore((state) => state.filter);
	const setFilter = useSellerInventoryUiStore((state) => state.setFilter);
	const search = useSellerInventoryUiStore((state) => state.search);
	const setSearch = useSellerInventoryUiStore((state) => state.setSearch);
	const debouncedSearch = useDebounced(search, SEARCH_DEBOUNCE_MS);
	const listFilter = React.useMemo(
		() => buildInventoryFilter(filter, debouncedSearch),
		[filter, debouncedSearch],
	);
	const list = useMyProducts(listFilter, { pageSize: PAGE_SIZE });
	const totalCount = useMyProductCount(buildInventoryFilter("all", ""));
	const lowCount = useMyProductCount(buildInventoryFilter("low", ""));
	const outCount = useMyProductCount(buildInventoryFilter("out", ""));
	const [expandedId, setExpandedId] = React.useState<string | null>(null);
	const items = list.products;
	const showSkeleton = list.loading;
	const defaultThreshold = totalCount.data?.defaultLowStockThreshold;

	const thresholdOf = React.useCallback(
		(product: SellerProductSummary) =>
			product.lowStockThreshold ?? defaultThreshold,
		[defaultThreshold],
	);

	const listError = React.useMemo(() => {
		if (!list.error) return null;
		const failure = actionFailure(list.error, defaults);
		return failure.kind === "message" ? failure.message : null;
	}, [list.error, defaults]);

	const onChanged = React.useCallback(() => {
		void invalidateSellerProducts();
	}, [invalidateSellerProducts]);

	const statusText = React.useCallback(
		(status: ProductStatus) =>
			optionalText(ut, catalogProductStatus(status)) ?? "",
		[ut],
	);

	const countText = (value: { data: { count: number } | null }) =>
		value.data === null ? "—" : value.data.count.toLocaleString();

	const exportCsv = () => {
		const rows = [
			[t("colName"), t("colTotalStock"), t("colStatus")],
			...items.map((p) => [
				p.title || t("untitled"),
				String(p.totalStock),
				statusText(p.status),
			]),
		];
		downloadCsv(`inventory-${new Date().toISOString().slice(0, 10)}.csv`, rows);
	};

	const toggleLabel = (p: SellerProductSummary) =>
		expandedId === p.id ? t("collapse") : t("adjust");

	const renderMobileInventoryDetails = React.useCallback(
		(p: SellerProductSummary) => (
			<>
				<div className="seller-mobile-disclosure__body">
					<SkuStockPanel
						productId={p.id}
						canWrite={canWrite}
						threshold={thresholdOf(p)}
						onChanged={onChanged}
					/>
				</div>
				<div className="seller-mobile-disclosure__actions">
					<ProductEditLink href={routes.editHref(p.id)} canWrite={canWrite} />
				</div>
			</>
		),
		[canWrite, thresholdOf, onChanged, routes],
	);

	const inventoryDisclosureSummary = React.useCallback(
		(p: SellerProductSummary): SellerMobileDisclosureSummary => {
			const name = p.title || t("untitled");
			const cover = imageUri(p.coverImage, "thumb");
			return {
				label: t("mobileItemLabel", { name }),
				leading: cover ? (
					// biome-ignore lint/performance/noImgElement: Seller product images may be remote API URLs.
					<img src={cover} alt="" loading="lazy" />
				) : (
					<SellerMobileDisclosureIcon name="category" />
				),
				title: name,
				meta: t("stockUnits", { count: p.totalStock }),
				status: (
					<span
						className={
							p.totalStock <= 0
								? "seller-orders__status seller-orders__status--pending"
								: "seller-orders__status seller-orders__status--complete"
						}
					>
						{statusText(p.status)}
					</span>
				),
			};
		},
		[statusText, t],
	);

	const searchBox = (className: string) => (
		<div className={className}>
			<AppIcon name="search" />
			<input
				type="search"
				value={search}
				onChange={(e) => setSearch(e.target.value)}
				placeholder={t("searchPlaceholder")}
				aria-label={t("searchLabel")}
			/>
		</div>
	);

	const filterSelect = (
		<select
			className="seller-inventory__select"
			value={filter}
			onChange={(e) =>
				setFilter(normalizeInventoryFilter(e.target.value) as InventoryFilter)
			}
			aria-label={t("filterLabel")}
		>
			<option value="all">{t("filterAll")}</option>
			<option value="low">{t("filterLow")}</option>
			<option value="out">{t("filterOut")}</option>
		</select>
	);

	const loadMore = list.hasMore && (
		<div className="seller-orders__more">
			<Button
				variant="bordered"
				color="default"
				size="sm"
				onClick={() => void list.loadMore()}
				disabled={list.loadingMore}
				isLoading={list.loadingMore}
				loadingLabel={t("loadingMore")}
			>
				{t("loadMore")}
			</Button>
		</div>
	);

	return (
		<SellerPageShell
			className="seller-inventory"
			title={t("title")}
			subtitle={t("subtitle")}
			actions={
				<>
					{searchBox("seller-orders__search seller-inventory__header-search")}
					<Button
						type="button"
						className="seller-orders__btn"
						onClick={() => void list.refresh()}
						disabled={showSkeleton}
						isLoading={showSkeleton}
						loadingLabel={t("refreshing")}
					>
						<AppIcon name="refresh" size={14} />
						{t("refresh")}
					</Button>
					<button
						type="button"
						className="seller-orders__btn seller-orders__btn--primary"
						onClick={exportCsv}
						disabled={items.length === 0}
					>
						<AppIcon name="download" /> {t("export")}
					</button>
				</>
			}
		>
			<section
				className="seller-inventory__stats seller-summary-rail seller-summary-rail--compact-phone"
				aria-label={t("summaryLabel")}
				// biome-ignore lint/a11y/noNoninteractiveTabindex: This horizontally scrollable summary needs a keyboard focus target.
				tabIndex={0}
			>
				<SummaryStatCard
					label={t("statTotal")}
					value={countText(totalCount)}
					tint="primary"
					icon={<AppIcon name="category" />}
				/>
				<SummaryStatCard
					label={t("statLow")}
					value={countText(lowCount)}
					tint="accent"
					icon={<AppIcon name="danger" />}
				/>
				<SummaryStatCard
					label={t("statOut")}
					value={countText(outCount)}
					tint="info"
					icon={<AppIcon name="box" />}
				/>
			</section>

			<section className="seller-inventory__panel">
				<div className="seller-inventory__mobile-toolbar">
					<div
						className="seller-inventory__mobile-toolbar-title"
						aria-live="polite"
					>
						{t("shown", { count: showSkeleton ? "—" : items.length })}
					</div>
					{searchBox("seller-orders__search seller-inventory__mobile-search")}
					<div className="seller-inventory__toolbar-actions">
						{filterSelect}
					</div>
				</div>

				{listError && (
					<p
						className="seller-inventory__error seller-inventory__error--mobile"
						role="alert"
					>
						{listError}
					</p>
				)}

				<div className="seller-inventory__card seller-mobile-disclosure-desktop">
					<div className="seller-inventory__toolbar">
						<h2 className="seller-inventory__toolbar-title">
							{t("tableTitle")}
						</h2>
						<div className="seller-inventory__toolbar-actions">
							{filterSelect}
						</div>
					</div>

					{listError && (
						<p className="seller-inventory__error" role="alert">
							{listError}
						</p>
					)}

					<ScrollableTableRegion label={t("tableLabel")}>
						<table
							className="seller-inventory__table"
							data-mobile-layout="cards"
						>
							<thead>
								<tr>
									<th>{t("colName")}</th>
									<th className="is-center">{t("colTotalStock")}</th>
									<th className="is-center">{t("colThreshold")}</th>
									<th className="is-center">{t("colStatus")}</th>
									<th className="is-center">{t("colActions")}</th>
								</tr>
							</thead>
							<tbody>
								{showSkeleton ? (
									<SellerInventorySkeletonRows rows={6} />
								) : items.length === 0 ? (
									<tr>
										<td colSpan={5} className="seller-orders__empty">
											<SellerEmptyState
												variant="inventory"
												searchQuery={search}
												seamless
											/>
										</td>
									</tr>
								) : (
									items.map((p) => (
										<React.Fragment key={p.id}>
											<tr>
												<td data-label={t("colName")}>
													<strong>{p.title || t("untitled")}</strong>
												</td>
												<td
													className="is-center"
													data-label={t("colTotalStock")}
												>
													<span
														className={
															p.totalStock <= 0
																? "seller-inventory__stock seller-inventory__stock--low"
																: "seller-inventory__stock"
														}
													>
														{p.totalStock}
													</span>
												</td>
												<td
													className="is-center seller-inventory__muted"
													data-label={t("colThreshold")}
												>
													{thresholdOf(p) ?? "—"}
												</td>
												<td className="is-center" data-label={t("colStatus")}>
													{statusText(p.status)}
												</td>
												<td className="is-center" data-label={t("colActions")}>
													<Button
														size="sm"
														variant="bordered"
														aria-expanded={expandedId === p.id}
														onClick={() =>
															setExpandedId((cur) =>
																cur === p.id ? null : p.id,
															)
														}
													>
														{toggleLabel(p)}
													</Button>{" "}
													<ProductEditLink
														href={routes.editHref(p.id)}
														canWrite={canWrite}
													/>
												</td>
											</tr>
											{expandedId === p.id && (
												<tr>
													<td colSpan={5}>
														<SkuStockPanel
															productId={p.id}
															canWrite={canWrite}
															threshold={thresholdOf(p)}
															onChanged={onChanged}
														/>
													</td>
												</tr>
											)}
										</React.Fragment>
									))
								)}
							</tbody>
						</table>
					</ScrollableTableRegion>
					{loadMore}
				</div>

				{showSkeleton ? (
					<div className="seller-mobile-disclosure-list">
						<div className="seller-orders__mobile-loading" role="status">
							{t("loading")}
						</div>
					</div>
				) : items.length === 0 ? (
					<div className="seller-mobile-disclosure-list">
						<div className="seller-orders__mobile-empty">
							<SellerEmptyState
								variant="inventory"
								searchQuery={search}
								seamless
							/>
						</div>
					</div>
				) : (
					<>
						<SellerMobileDisclosureList
							items={items}
							getKey={inventoryDisclosureKey}
							getSummary={inventoryDisclosureSummary}
							renderDetails={renderMobileInventoryDetails}
							deferDetailsUntilExpanded
							ariaLabel={t("listLabel")}
							resetKey={`${filter}:${debouncedSearch}`}
						/>
						{list.hasMore && (
							<div className="seller-mobile-disclosure-list">{loadMore}</div>
						)}
					</>
				)}
			</section>
		</SellerPageShell>
	);
}

function inventoryDisclosureKey(product: SellerProductSummary): string {
	return product.id;
}

function ProductEditLink({
	href,
	canWrite,
}: {
	href: string;
	canWrite: boolean;
}) {
	return (
		<Link
			href={href}
			data-hkui-button=""
			className="seller-orders__action"
			title={productRowActionHint(canWrite)}
		>
			{productRowActionLabel(canWrite)}
		</Link>
	);
}
