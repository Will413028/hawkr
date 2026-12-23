"use client";

import {
	ProductStatus,
	type SellerProductSummary,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { ScrollableTableRegion } from "@/components/shared/ScrollableTableRegion";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { PostImageIcon } from "@/features/feed/components/PostMetricIcons";
import { formatTaipeiDate } from "@/lib/date/taipei";
import {
	useInvalidateSellerProducts,
	useMyProductKpi,
	useMyProducts,
} from "@/lib/hooks/useSellerProducts";
import { useMyOnboarding } from "@/lib/hooks/useSellerSelf";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";
import { minorUnits, minorUnitsOrZero } from "@/lib/money/minor-units";
import { BATCH_ARCHIVE_MAX } from "@/lib/products/repo";
import { formatNullableCount } from "@/lib/seller/order-dashboard-counts";
import { useProductRepo, useSellerDataScope } from "@/lib/seller-data/scope";
import { SellerEmptyState } from "../components/SellerEmptyState";
import {
	SellerMobileDisclosureList,
	type SellerMobileDisclosureSummary,
} from "../components/SellerMobileDisclosureList";
import { SellerProductsSkeletonRows } from "../components/SellerPageSkeletons";
import ShelfStatusControl from "../components/ShelfStatusControl";
import {
	nextSummaryTabIndex,
	SummaryStatCard,
} from "../components/SummaryStatCard";
import ShippingFeePrerequisiteNotice from "./components/ShippingFeePrerequisiteNotice";
import ProductReviewsDrawer from "./ProductReviewsDrawer";
import {
	actionFailure,
	batchFailure,
	deleteProduct,
	setShelfStatus,
	unpublishProducts,
} from "./productActions";
import { buildMyProductFilter } from "./productFilter";
import { productRoutes } from "./productRoutes";
import {
	productRowActionHint,
	productRowActionLabel,
} from "./productsCapabilityCopy";
import { useSellerProductsUiStore } from "./productsUiStore";
import SkuPricePanel from "./SkuPricePanel";
import { useCategoryNames } from "./useCategoryNames";
import { useProductReviewsDrawer } from "./useProductReviewsDrawer";

const SEARCH_DEBOUNCE_MS = 300;

type ShelfCode = "4001" | "4003" | "4004";

function shelfCode(status: ProductStatus): ShelfCode {
	if (status === ProductStatus.ACTIVE) return "4004";
	if (status === ProductStatus.ARCHIVED) return "4003";
	return "4001";
}

function shelfTarget(target: "4003" | "4004"): ProductStatus {
	return target === "4004" ? ProductStatus.ACTIVE : ProductStatus.ARCHIVED;
}

function useDebounced<T>(value: T, delayMs: number): T {
	const [debounced, setDebounced] = React.useState(value);
	React.useEffect(() => {
		const id = window.setTimeout(() => setDebounced(value), delayMs);
		return () => window.clearTimeout(id);
	}, [value, delayMs]);
	return debounced;
}

export default function ProductsPage() {
	const scope = useSellerDataScope();
	const repo = useProductRepo();
	const t = useTranslations("sellerCenter.products");
	const defaults = useDefaultErrorText();
	const queryClient = useQueryClient();
	const routes = React.useMemo(() => productRoutes(scope), [scope]);
	const canPublish = scope.hasCapability(Capability.PRODUCTS_PUBLISH);
	const canWrite = scope.hasCapability(Capability.PRODUCTS_WRITE);
	const canDelete = scope.hasCapability(Capability.PRODUCTS_DELETE);
	const canReadReviews = scope.hasCapability("reviews.read");
	const invalidateSellerProducts = useInvalidateSellerProducts();
	const { onboarding, refetch: refetchOnboarding } = useMyOnboarding();
	const categoryNames = useCategoryNames();

	const statusFilter = useSellerProductsUiStore((state) => state.statusFilter);
	const setStatusFilter = useSellerProductsUiStore(
		(state) => state.setStatusFilter,
	);
	const search = useSellerProductsUiStore((state) => state.search);
	const setSearch = useSellerProductsUiStore((state) => state.setSearch);
	const debouncedSearch = useDebounced(search, SEARCH_DEBOUNCE_MS);
	const filter = React.useMemo(
		() => buildMyProductFilter(statusFilter, debouncedSearch),
		[statusFilter, debouncedSearch],
	);

	const list = useMyProducts(filter);
	const kpi = useMyProductKpi();
	const items = list.products;
	const listBooting = list.loading;

	const { reviewsTarget, openReviews, closeReviews } =
		useProductReviewsDrawer();
	const [priceProductId, setPriceProductId] = React.useState<string | null>(
		null,
	);
	const [busyId, setBusyId] = React.useState<string | null>(null);
	const [deletingId, setDeletingId] = React.useState<string | null>(null);
	const [message, setMessage] = React.useState<string | null>(null);
	const [error, setError] = React.useState<string | null>(null);
	const [selectedIds, setSelectedIds] = React.useState<string[]>([]);
	const [batchBusy, setBatchBusy] = React.useState(false);

	const listErrorText = React.useMemo(() => {
		if (!list.error) return null;
		const failure = actionFailure(list.error, defaults);
		return failure.kind === "message" ? failure.message : null;
	}, [list.error, defaults]);

	const refreshAll = React.useCallback(async () => {
		await invalidateSellerProducts();
	}, [invalidateSellerProducts]);

	React.useEffect(() => {
		setSelectedIds((prev) => {
			const present = new Set(items.map((p) => p.id));
			const next = prev.filter((id) => present.has(id));
			return next.length === prev.length ? prev : next;
		});
	}, [items]);

	const failWith = React.useCallback(
		async (e: unknown, conflictText: string) => {
			const failure = actionFailure(e, defaults);
			if (failure.kind === "conflict") {
				setError(conflictText);
				await refreshAll();
				return;
			}
			setError(failure.message);
		},
		[defaults, refreshAll],
	);

	const handleSetStatus = React.useCallback(
		async (product: SellerProductSummary, target: "4003" | "4004") => {
			setBusyId(product.id);
			setError(null);
			setMessage(null);
			try {
				await setShelfStatus(repo, product, shelfTarget(target));
				await refreshAll();
			} catch (e) {
				await failWith(e, t("actionConflict"));
				if (target === "4004") void refetchOnboarding();
			} finally {
				setBusyId(null);
			}
		},
		[failWith, refetchOnboarding, refreshAll, repo, t],
	);

	const handleDelete = React.useCallback(
		async (product: SellerProductSummary) => {
			const name = product.title || "未命名商品";
			if (
				typeof window !== "undefined" &&
				!window.confirm(`確定要刪除「${name}」嗎？此動作無法復原。`)
			) {
				return;
			}
			setBusyId(product.id);
			setDeletingId(product.id);
			setError(null);
			setMessage(null);
			try {
				await deleteProduct(repo, product);
				await refreshAll();
			} catch (e) {
				await failWith(e, t("actionConflict"));
			} finally {
				setBusyId(null);
				setDeletingId(null);
			}
		},
		[failWith, refreshAll, repo, t],
	);

	const toggleSelected = React.useCallback((id: string) => {
		setSelectedIds((prev) =>
			prev.includes(id) ? prev.filter((v) => v !== id) : [...prev, id],
		);
	}, []);

	const selectable = React.useMemo(
		() => items.filter((p) => p.status === ProductStatus.ACTIVE),
		[items],
	);

	const handleBatchUnpublish = React.useCallback(async () => {
		const targets = items.filter((p) => selectedIds.includes(p.id));
		if (targets.length === 0) return;
		if (
			typeof window !== "undefined" &&
			!window.confirm(t("batchUnpublishConfirm", { count: targets.length }))
		) {
			return;
		}
		setBatchBusy(true);
		setError(null);
		setMessage(null);
		try {
			await unpublishProducts(repo, targets);
			setMessage(t("batchUnpublished", { count: targets.length }));
			setSelectedIds([]);
			await refreshAll();
		} catch (e) {
			const failure = batchFailure(e, defaults);
			if (failure.kind === "conflict") {
				setError(t("batchConflict"));
				setSelectedIds([]);
				await refreshAll();
			} else {
				setError(failure.message);
			}
		} finally {
			setBatchBusy(false);
		}
	}, [defaults, items, refreshAll, repo, selectedIds, t]);

	const handlePriceSaved = React.useCallback(() => {
		void queryClient.invalidateQueries({
			queryKey: scope.keys.products(),
		});
		void invalidateSellerProducts();
	}, [invalidateSellerProducts, queryClient, scope]);

	const summaryStats = kpi.data;
	const knownTotal = summaryStats?.total ?? null;

	const handleSummaryTabKeyDown = React.useCallback(
		(event: React.KeyboardEvent<HTMLDivElement>) => {
			const currentTab = (
				event.target as HTMLElement
			).closest<HTMLButtonElement>('button[role="tab"]');
			if (!currentTab || !event.currentTarget.contains(currentTab)) return;

			const tabs = Array.from(
				event.currentTarget.querySelectorAll<HTMLButtonElement>(
					'button[role="tab"]',
				),
			);
			const nextIndex = nextSummaryTabIndex(
				event.key,
				tabs.indexOf(currentTab),
				tabs.length,
			);
			if (nextIndex === null) return;

			event.preventDefault();
			const nextTab = tabs[nextIndex];
			nextTab.focus();
			nextTab.click();
		},
		[],
	);

	const renderMobileProductDetails = React.useCallback(
		(p: SellerProductSummary) => {
			const productName = p.title || "未命名商品";
			const score = ratingValue(p);
			const busy = busyId === p.id;
			return (
				<>
					<div className="seller-mobile-disclosure__body">
						<div className="seller-mobile-disclosure__detail-row">
							<span>評分</span>
							<RatingCell
								productName={productName}
								onOpen={
									canReadReviews
										? () =>
												openReviews({
													id: p.id,
													name: productName,
													image: imageUri(p.coverImage, "thumb"),
												})
										: undefined
								}
							>
								{score != null ? (
									<span className="inline-flex items-center gap-1">
										<AppIcon
											name="star"
											size={13}
											fill
											className="shrink-0 text-[var(--hkui-warning)]"
										/>
										<span className="font-medium tabular-nums">
											{score.toFixed(1)}
										</span>
									</span>
								) : (
									<span className="tabular-nums">—</span>
								)}
								{canReadReviews && (
									<AppIcon name="chat" size={14} className="shrink-0" />
								)}
							</RatingCell>
						</div>
						<div className="seller-mobile-disclosure__detail-row">
							<span>分類</span>
							<strong>{categoryNames.get(p.categoryId) || "—"}</strong>
						</div>
						<div className="seller-mobile-disclosure__detail-row">
							<span>庫存</span>
							<strong>{p.totalStock}</strong>
						</div>
						<div className="seller-mobile-disclosure__detail-row">
							<span>收藏</span>
							<strong>{p.favoriteCount}</strong>
						</div>
						<div className="seller-mobile-disclosure__detail-row">
							<span>銷量</span>
							<strong>{p.salesCount}</strong>
						</div>
						<div className="seller-mobile-disclosure__detail-row">
							<span>上架時間</span>
							<strong>{formatListedDate(p)}</strong>
						</div>
						<div className="seller-mobile-disclosure__detail-row">
							<span>上架狀態</span>
							<ShelfStatusControl
								status={shelfCode(p.status)}
								busy={busy && deletingId !== p.id}
								onToggle={
									deletingId === p.id || !canPublish
										? undefined
										: (target) => {
												void handleSetStatus(p, target);
											}
								}
							/>
						</div>
					</div>

					<div className="seller-mobile-disclosure__actions">
						{canPublish && (
							<label className="inline-flex min-h-11 min-w-max flex-none cursor-pointer items-center gap-2 rounded-[var(--hkui-radius-md)] border border-[var(--hkui-divider)] px-3 text-sm font-semibold">
								<input
									type="checkbox"
									className="size-5"
									aria-label={`選取 ${productName}`}
									checked={selectedIds.includes(p.id)}
									disabled={
										p.status !== ProductStatus.ACTIVE ||
										(!selectedIds.includes(p.id) &&
											selectedIds.length >= BATCH_ARCHIVE_MAX)
									}
									onChange={() => toggleSelected(p.id)}
								/>
								<span>選取</span>
							</label>
						)}
						<Link
							href={routes.editHref(p.id)}
							className="seller-table__action"
							title={productRowActionHint(canWrite)}
						>
							{productRowActionLabel(canWrite)}
						</Link>
						{routes.previewHref && (
							<Link
								href={routes.previewHref(p.id)}
								className="seller-table__action"
								title={t("previewHint")}
							>
								{t("preview")}
							</Link>
						)}
						{canWrite && (
							<button
								type="button"
								className="seller-table__action"
								onClick={() => setPriceProductId(p.id)}
							>
								{t("price.action")}
							</button>
						)}
						{canDelete && (
							<RowDeleteButton
								status={p.status}
								busy={busy}
								deleting={deletingId === p.id}
								productName={productName}
								onDelete={() => void handleDelete(p)}
							/>
						)}
					</div>
				</>
			);
		},
		[
			busyId,
			canDelete,
			canPublish,
			canReadReviews,
			canWrite,
			categoryNames,
			deletingId,
			handleDelete,
			handleSetStatus,
			openReviews,
			routes.previewHref,
			routes,
			selectedIds,
			t,
			toggleSelected,
		],
	);

	const activeFilter = statusFilter;

	return (
		<SellerPageShell
			className="seller-products"
			title="商品管理"
			subtitle={`總共 ${knownTotal === null ? "—" : knownTotal.toLocaleString()} 件商品`}
			actions={
				<>
					<Button
						type="button"
						className="seller-orders__btn"
						onClick={() => void refreshAll()}
						disabled={listBooting}
						isLoading={listBooting}
						loadingLabel="重新整理中…"
					>
						<AppIcon name="refresh" size={14} />
						<span className="inline-block min-w-[4em] text-center">
							重新整理
						</span>
					</Button>
					{canWrite && (
						<Link
							href={routes.newHref}
							data-hkui-button=""
							className="seller-orders__btn seller-orders__btn--primary"
						>
							＋ 新增商品
						</Link>
					)}
				</>
			}
		>
			<ShippingFeePrerequisiteNotice onboarding={onboarding} />
			<div
				className="seller-inventory__stats seller-summary-rail seller-summary-rail--compact-phone seller-inventory__stats--5"
				role="tablist"
				aria-label="商品狀態篩選"
				aria-orientation="horizontal"
				onKeyDown={handleSummaryTabKeyDown}
			>
				<SummaryStatCard
					label="總商品數"
					value={formatNullableCount(summaryStats?.total ?? null)}
					tint="primary"
					icon={<IconBoxes />}
					active={activeFilter === undefined}
					tabIndex={activeFilter === undefined ? 0 : -1}
					onClick={() => setStatusFilter(undefined)}
				/>

				<SummaryStatCard
					label="上架中"
					value={formatNullableCount(summaryStats?.active ?? null)}
					tint="info"
					icon={<IconCheck />}
					active={activeFilter === "active"}
					tabIndex={activeFilter === "active" ? 0 : -1}
					onClick={() => setStatusFilter("active")}
				/>

				<SummaryStatCard
					label="下架中"
					value={formatNullableCount(summaryStats?.archived ?? null)}
					tint="accent"
					icon={<IconHidden />}
					active={activeFilter === "archived"}
					tabIndex={activeFilter === "archived" ? 0 : -1}
					onClick={() => setStatusFilter("archived")}
				/>

				<SummaryStatCard
					label="庫存預警"
					value={formatNullableCount(summaryStats?.lowStock ?? null)}
					tint="accent"
					icon={<IconAlert />}
					active={activeFilter === "low_stock"}
					tabIndex={activeFilter === "low_stock" ? 0 : -1}
					onClick={() => setStatusFilter("low_stock")}
				/>
				<SummaryStatCard
					label="草稿"
					value={formatNullableCount(summaryStats?.draft ?? null)}
					tint="secondary"
					icon={<IconDraft />}
					active={activeFilter === "draft"}
					tabIndex={activeFilter === "draft" ? 0 : -1}
					onClick={() => setStatusFilter("draft")}
				/>
			</div>
			<section className="seller-products__panel">
				<div className="seller-products__toolbar">
					<div className="seller-products__toolbar-title" aria-live="polite">
						顯示 {listBooting ? "—" : items.length.toLocaleString()} 件
					</div>
					<div className="seller-orders__search">
						<IconSearch />
						<input
							className="seller-products__search-input"
							type="search"
							value={search}
							onChange={(e) => setSearch(e.target.value)}
							placeholder={t("searchPlaceholder")}
							aria-label="搜尋商品"
						/>
					</div>
				</div>

				{canPublish && selectedIds.length > 0 && (
					<div className="adm-batch-bar">
						<div className="adm-batch-bar__lead">
							<AppIcon name="check" size={18} fill />
							<strong>已選取 {selectedIds.length} 項</strong>
						</div>
						<div className="adm-batch-bar__actions">
							<Button
								type="button"
								color="primary"
								size="sm"
								onClick={() => void handleBatchUnpublish()}
								disabled={batchBusy}
								isLoading={batchBusy}
								loadingLabel="批次下架中…"
							>
								批次下架
							</Button>
						</div>
					</div>
				)}

				{message && (
					<p className="seller-products__notice" role="status">
						{message}
					</p>
				)}

				{(error || listErrorText) && (
					<p className="seller-products__error" role="alert">
						{error ?? listErrorText}
					</p>
				)}

				<div className="seller-orders__card seller-products__card seller-mobile-disclosure-desktop">
					<ScrollableTableRegion label="商品表格">
						<table
							className={`seller-orders__table seller-products-table${
								canPublish ? "" : " seller-products-table--noselect"
							}`}
							data-mobile-layout="cards"
						>
							<thead>
								<tr>
									{canPublish && (
										<th className="seller-products-table__check">
											<label className="seller-products-table__check-hit">
												<input
													type="checkbox"
													aria-label="選取全部商品"
													checked={
														selectable.length > 0 &&
														selectedIds.length ===
															Math.min(selectable.length, BATCH_ARCHIVE_MAX)
													}
													onChange={(e) =>
														setSelectedIds(
															e.target.checked
																? selectable
																		.slice(0, BATCH_ARCHIVE_MAX)
																		.map((p) => p.id)
																: [],
														)
													}
												/>
											</label>
										</th>
									)}
									<th>商品</th>
									<th>評分</th>
									<th>分類</th>
									<th>價格</th>
									<th>庫存</th>
									<th>收藏</th>
									<th>銷量</th>
									<th>上架時間</th>
									<th>狀態</th>
									<th>操作</th>
								</tr>
							</thead>
							<tbody>
								{listBooting ? (
									<SellerProductsSkeletonRows
										rows={6}
										delegated={false}
										canPublish={canPublish}
									/>
								) : items.length === 0 ? (
									<tr>
										<td
											colSpan={10 + (canPublish ? 1 : 0)}
											className="seller-orders__empty"
										>
											<SellerEmptyState
												variant="products"
												searchQuery={search}
												seamless
											/>
										</td>
									</tr>
								) : (
									items.map((p) => {
										const productName = p.title || "未命名商品";
										const score = ratingValue(p);
										return (
											<tr key={p.id} className="seller-products-table__row">
												{canPublish && (
													<td
														className="seller-products-table__check"
														data-label="選取"
													>
														<label className="seller-products-table__check-hit">
															<input
																type="checkbox"
																aria-label={`選取 ${productName}`}
																checked={selectedIds.includes(p.id)}
																disabled={
																	p.status !== ProductStatus.ACTIVE ||
																	(!selectedIds.includes(p.id) &&
																		selectedIds.length >= BATCH_ARCHIVE_MAX)
																}
																onChange={() => toggleSelected(p.id)}
															/>
														</label>
													</td>
												)}
												<td data-label="商品">
													<Link
														href={routes.editHref(p.id)}
														className="seller-products-table__product"
													>
														<span className="seller-products-table__thumb">
															{p.coverImage ? (
																// biome-ignore lint/performance/noImgElement: Image URIs come from the image gateway template.
																<img
																	src={imageUri(p.coverImage, "thumb")}
																	alt=""
																	loading="eager"
																/>
															) : (
																<span aria-hidden="true">
																	<PostImageIcon size={20} />
																</span>
															)}
														</span>
														<span>
															<strong>{productName}</strong>
														</span>
													</Link>
												</td>
												<td
													className="seller-products-table__muted"
													data-label="評分"
												>
													<RatingCell
														productName={productName}
														onOpen={
															canReadReviews
																? () =>
																		openReviews({
																			id: p.id,
																			name: productName,
																			image: imageUri(p.coverImage, "thumb"),
																		})
																: undefined
														}
													>
														{score != null ? (
															<span className="inline-flex items-center gap-1">
																<AppIcon
																	name="star"
																	size={13}
																	fill
																	className="shrink-0 text-[var(--hkui-warning)]"
																/>
																<span className="font-medium tabular-nums text-[var(--hkui-foreground)]">
																	{score.toFixed(1)}
																</span>
															</span>
														) : (
															<span className="tabular-nums">—</span>
														)}
														{canReadReviews && (
															<AppIcon
																name="chat"
																size={14}
																className="shrink-0"
															/>
														)}
													</RatingCell>
												</td>
												<td
													className="seller-products-table__muted"
													data-label="分類"
												>
													{categoryNames.get(p.categoryId) || "—"}
												</td>
												<td
													className="seller-products-table__price"
													data-label="價格"
												>
													{priceDisplay(p)}
												</td>
												<td
													className="seller-products-table__strong"
													data-label="庫存"
												>
													{p.totalStock}
												</td>
												<td
													className="seller-products-table__muted"
													data-label="收藏"
												>
													{p.favoriteCount}
												</td>
												<td
													className="seller-products-table__strong"
													data-label="銷量"
												>
													{p.salesCount}
												</td>
												<td
													className="seller-products-table__muted"
													data-label="上架時間"
												>
													{formatListedDate(p)}
												</td>
												<td data-label="狀態">
													<ShelfStatusControl
														status={shelfCode(p.status)}
														busy={busyId === p.id && deletingId !== p.id}
														onToggle={
															deletingId === p.id || !canPublish
																? undefined
																: (target) => {
																		void handleSetStatus(p, target);
																	}
														}
													/>
												</td>
												<td data-label="操作">
													<div className="seller-products-table__actions">
														<Link
															href={routes.editHref(p.id)}
															className="seller-table__action"
															title={productRowActionHint(canWrite)}
														>
															{productRowActionLabel(canWrite)}
														</Link>
														{routes.previewHref && (
															<Link
																href={routes.previewHref(p.id)}
																className="seller-table__action"
																title={t("previewHint")}
															>
																{t("preview")}
															</Link>
														)}
														{canWrite && (
															<button
																type="button"
																className="seller-table__action"
																onClick={() => setPriceProductId(p.id)}
															>
																{t("price.action")}
															</button>
														)}
														{canDelete && (
															<RowDeleteButton
																status={p.status}
																busy={busyId === p.id}
																deleting={deletingId === p.id}
																productName={productName}
																onDelete={() => void handleDelete(p)}
															/>
														)}
													</div>
												</td>
											</tr>
										);
									})
								)}
							</tbody>
						</table>
					</ScrollableTableRegion>

					{list.hasMore && (
						<div className="seller-orders__more">
							<Button
								variant="bordered"
								color="default"
								size="sm"
								onClick={() => void list.loadMore()}
								disabled={list.loadingMore}
								isLoading={list.loadingMore}
								loadingLabel="載入更多商品中…"
							>
								載入更多
							</Button>
						</div>
					)}
				</div>

				{listBooting ? (
					<div className="seller-mobile-disclosure-list">
						<div className="seller-orders__mobile-loading" role="status">
							載入商品中…
						</div>
					</div>
				) : items.length === 0 ? (
					<div className="seller-mobile-disclosure-list">
						<div className="seller-orders__mobile-empty">
							<SellerEmptyState
								variant="products"
								searchQuery={search}
								seamless
							/>
						</div>
					</div>
				) : (
					<>
						<SellerMobileDisclosureList
							items={items}
							getKey={productDisclosureKey}
							getSummary={productDisclosureSummary}
							renderDetails={renderMobileProductDetails}
							ariaLabel="商品清單"
							resetKey={`${String(statusFilter ?? "all")}:${debouncedSearch}`}
						/>
						{list.hasMore && (
							<div className="seller-mobile-disclosure-list">
								<div className="seller-orders__more">
									<Button
										variant="bordered"
										color="default"
										size="sm"
										onClick={() => void list.loadMore()}
										disabled={list.loadingMore}
										isLoading={list.loadingMore}
										loadingLabel="載入更多商品中…"
									>
										載入更多
									</Button>
								</div>
							</div>
						)}
					</>
				)}
			</section>

			<SkuPricePanel
				key={priceProductId ?? "closed"}
				productId={priceProductId}
				onClose={() => setPriceProductId(null)}
				onSaved={handlePriceSaved}
			/>
			{canReadReviews && (
				<ProductReviewsDrawer target={reviewsTarget} onClose={closeReviews} />
			)}
		</SellerPageShell>
	);
}

function productDisclosureKey(product: SellerProductSummary): string {
	return product.id;
}

function productDisclosureSummary(
	product: SellerProductSummary,
): SellerMobileDisclosureSummary {
	const name = product.title || "未命名商品";
	return {
		label: `商品「${name}」`,
		leading: product.coverImage ? (
			// biome-ignore lint/performance/noImgElement: Image URIs come from the image gateway template.
			<img src={imageUri(product.coverImage, "thumb")} alt="" loading="lazy" />
		) : (
			<PostImageIcon size={18} />
		),
		title: name,
		meta: priceSummaryText(product),
		status: <ShelfStatusControl status={shelfCode(product.status)} />,
	};
}

function RatingCell({
	productName,
	onOpen,
	children,
}: {
	productName: string;
	onOpen: (() => void) | undefined;
	children: React.ReactNode;
}) {
	if (!onOpen) {
		return <span className="inline-flex items-center gap-1.5">{children}</span>;
	}
	return (
		<button
			type="button"
			className="inline-flex items-center gap-1.5 rounded-[var(--hkui-radius-sm)] px-1.5 py-1 leading-none text-inherit transition-colors hover:bg-[var(--hkui-content2)] hover:text-[var(--hkui-foreground)] focus-visible:!outline-none focus-visible:![box-shadow:var(--hkui-focus-ring)]"
			onClick={onOpen}
			aria-label={`查看「${productName}」的買家評論`}
			title="查看買家評論"
		>
			{children}
		</button>
	);
}

function priceRange(lo: bigint, hi: bigint): string {
	return lo === hi
		? `NT$ ${lo.toLocaleString()}`
		: `NT$ ${lo.toLocaleString()} - ${hi.toLocaleString()}`;
}

function priceSummaryText(p: SellerProductSummary): string {
	return priceRange(minorUnitsOrZero(p.minPrice), minorUnitsOrZero(p.maxPrice));
}

function priceDisplay(p: SellerProductSummary) {
	const main = priceSummaryText(p);
	const list =
		p.compareAtMinPrice !== undefined && p.compareAtMaxPrice !== undefined
			? priceRange(
					minorUnits(p.compareAtMinPrice),
					minorUnits(p.compareAtMaxPrice),
				)
			: null;
	return (
		<>
			<span>{main}</span>
			{list && list !== main && (
				<small className="seller-products-table__price-strike">{list}</small>
			)}
		</>
	);
}

function ratingValue(p: SellerProductSummary): number | null {
	return p.ratingAverage !== undefined && p.ratingAverage > 0
		? p.ratingAverage
		: null;
}

function formatListedDate(p: SellerProductSummary): string {
	const at = p.firstPublishTime;
	if (!at) return "—";
	return formatTaipeiDate(Number(at.seconds) * 1000) || "—";
}

function IconSearch() {
	return <AppIcon name="search" />;
}

function IconBoxes() {
	return <AppIcon name="category" />;
}

function IconCheck() {
	return <AppIcon name="check" />;
}

function IconAlert() {
	return <AppIcon name="danger" />;
}

function IconHidden() {
	return <AppIcon name="hide" />;
}

function IconDraft() {
	return <AppIcon name="document" />;
}

function RowDeleteButton({
	status,
	busy,
	deleting,
	productName,
	onDelete,
}: {
	status: ProductStatus;
	busy: boolean;
	deleting: boolean;
	productName: string;
	onDelete: () => void;
}) {
	if (status === ProductStatus.ACTIVE) return null;

	return (
		<Button
			type="button"
			variant="light"
			color="danger"
			size="sm"
			isIconOnly
			className="seller-products-table__delete"
			aria-label={`刪除 ${productName}`}
			title="刪除"
			disabled={busy}
			isLoading={deleting}
			loadingLabel={`刪除「${productName}」中…`}
			onClick={onDelete}
		>
			<AppIcon name="delete" size={16} />
		</Button>
	);
}
