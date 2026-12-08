"use client";

import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { ScrollableTableRegion } from "@/components/shared/ScrollableTableRegion";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { targetStoreLabel } from "@/features/delegated-operations/confirm-content";
import { delegatedBatchFailureText } from "@/features/delegated-operations/load-failure";
import { PostImageIcon } from "@/features/feed/components/PostMetricIcons";
import { ApiClientError } from "@/lib/api/client";
import type { DelegatedMutationMeta } from "@/lib/api/delegated";
import { PRODUCT_STATUS_LABEL, ProductStatus } from "@/lib/codemeta/enums";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useInvalidateSellerProducts } from "@/lib/hooks/useSellerProducts";
import { useMyOnboarding } from "@/lib/hooks/useSellerSelf";
import { ossImageUrl } from "@/lib/media/cdn";
import {
	fetchSellerSalesCounts,
	type SellerProductListItem,
} from "@/lib/products/seller-repo";
import { formatNullableCount } from "@/lib/seller/order-dashboard-counts";
import { delegatedProductKpi } from "@/lib/seller-data/delegated-product-kpi";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { SellerEmptyState } from "../components/SellerEmptyState";
import {
	SellerMobileDisclosureList,
	type SellerMobileDisclosureSummary,
} from "../components/SellerMobileDisclosureList";
import { SellerProductsSkeletonRows } from "../components/SellerPageSkeletons";
import ShelfStatusControl, {
	resolveShelfState,
} from "../components/ShelfStatusControl";
import {
	nextSummaryTabIndex,
	SummaryStatCard,
} from "../components/SummaryStatCard";
import ShippingFeePrerequisiteNotice from "./components/ShippingFeePrerequisiteNotice";
import ProductEditDrawer, { openDrawerOnPlainClick } from "./ProductEditDrawer";
import ProductReviewsDrawer from "./ProductReviewsDrawer";
import {
	delegatedProductsSubtitle,
	productRowActionHint,
	productRowActionLabel,
} from "./productsCapabilityCopy";
import { useSellerProductsUiStore } from "./productsUiStore";
import { useProductEditDrawer } from "./useProductEditDrawer";
import { useProductReviewsDrawer } from "./useProductReviewsDrawer";

const PAGE_SIZE = 20;

export default function ProductsPage() {
	const scope = useSellerDataScope();
	const delegated = scope.mode === "delegated";

	const delegatedProductRoot = `/adm/${encodeURIComponent(
		scope.ownerStoreId ?? "",
	)}/products`;

	const targetStore = targetStoreLabel(
		scope.ownerStoreName,
		scope.ownerStoreId,
	);

	const canPublish = !delegated || scope.hasCapability("products.publish");

	const canWrite = !delegated || scope.hasCapability("products.write");
	const productRepo = scope.repos.products;
	const invalidateSellerProducts = useInvalidateSellerProducts();
	const { onboarding, refetch: refetchOnboarding } = useMyOnboarding();

	const [items, setItems] = React.useState<SellerProductListItem[]>([]);
	const [summaryItems, setSummaryItems] = React.useState<
		SellerProductListItem[]
	>([]);
	const [total, setTotal] = React.useState(0);
	const [summaryTotal, setSummaryTotal] = React.useState(0);
	const [page, setPage] = React.useState(1);
	const [loading, setLoading] = React.useState(false);
	const [loadingMore, setLoadingMore] = React.useState(false);
	const [error, setError] = React.useState<string | null>(null);
	const statusFilter = useSellerProductsUiStore((state) => state.statusFilter);
	const setStatusFilter = useSellerProductsUiStore(
		(state) => state.setStatusFilter,
	);
	const search = useSellerProductsUiStore((state) => state.search);
	const setSearch = useSellerProductsUiStore((state) => state.setSearch);
	const {
		editProductId,
		expanded: editExpanded,
		openEdit,
		closeEdit,
		toggleExpanded: toggleEditExpanded,
	} = useProductEditDrawer();
	const { reviewsTarget, openReviews, closeReviews } =
		useProductReviewsDrawer();
	const [salesMap, setSalesMap] = React.useState<Map<string, number>>(
		new Map(),
	);

	const [delegatedTotals, setDelegatedTotals] = React.useState<{
		all: number;
		active: number;
		off: number;
		draft: number;
	} | null>(null);

	const refreshSummary = React.useCallback(async () => {
		if (delegated) {
			try {
				const [all, active, off, draft] = await Promise.all([
					productRepo.fetchSellerProducts({ page: 1, pageSize: 1 }),
					productRepo.fetchSellerProducts({
						page: 1,
						pageSize: 1,
						status: "4004",
					}),
					productRepo.fetchSellerProducts({
						page: 1,
						pageSize: 1,
						status: "4003",
					}),
					productRepo.fetchSellerProducts({
						page: 1,
						pageSize: 1,
						status: "4001",
					}),
				]);
				setDelegatedTotals({
					all: all.total,
					active: active.total,
					off: off.total,
					draft: draft.total,
				});
			} catch {
				setDelegatedTotals(null);
			}
			return;
		}
		try {
			const r = await productRepo.fetchSellerProducts({
				page: 1,
				pageSize: 100,
			});
			setSummaryItems(r.records);
			setSummaryTotal(r.total);
		} catch {
			setSummaryItems([]);
			setSummaryTotal(0);
		}
	}, [delegated, productRepo]);

	const reloadProducts = React.useCallback(async (): Promise<
		SellerProductListItem[]
	> => {
		const r = await productRepo.fetchSellerProducts({
			page: 1,
			pageSize: PAGE_SIZE,
			status:
				statusFilter === "low_stock" || statusFilter === undefined
					? undefined
					: statusFilter,
		});
		setItems(r.records);
		setTotal(r.total);
		setPage(1);
		return r.records;
	}, [productRepo, statusFilter]);

	const refresh = React.useCallback(async () => {
		setLoading(true);
		setError(null);
		try {
			await reloadProducts();
		} catch (e) {
			setError(e instanceof Error ? e.message : "載入商品失敗");
		} finally {
			setLoading(false);
		}
	}, [reloadProducts]);

	const handleRefresh = React.useCallback(async () => {
		await Promise.all([refresh(), refreshSummary()]);
		void invalidateSellerProducts();
	}, [refresh, refreshSummary, invalidateSellerProducts]);

	const loadMore = async () => {
		setLoadingMore(true);
		try {
			const r = await productRepo.fetchSellerProducts({
				page: page + 1,
				pageSize: PAGE_SIZE,
				status:
					statusFilter === "low_stock" || statusFilter === undefined
						? undefined
						: statusFilter,
			});
			setItems((prev) => [...prev, ...r.records]);
			setPage(r.page);
		} catch {
		} finally {
			setLoadingMore(false);
		}
	};

	const [busyId, setBusyId] = React.useState<string | null>(null);
	const [deletingId, setDeletingId] = React.useState<string | null>(null);

	const patchStatusLocal = React.useCallback(
		(id: string, status: string, version?: string) => {
			const patch = (p: SellerProductListItem) =>
				String(p.id) === id
					? { ...p, status, ...(version ? { version } : {}) }
					: p;
			setItems((prev) => prev.map(patch));
			setSummaryItems((prev) => prev.map(patch));
		},
		[],
	);

	const [statusConflict, setStatusConflict] = React.useState<{
		product: SellerProductListItem;
		target: "4003" | "4004";
		reason: string;
		notifySeller: boolean;
	} | null>(null);

	const runSetStatus = React.useCallback(
		async (
			product: SellerProductListItem,
			target: "4003" | "4004",
			meta: DelegatedMutationMeta | undefined,
		) => {
			const id = String(product.id);
			setBusyId(id);
			setError(null);
			try {
				const written = await productRepo.updateProductStatus(id, target, meta);
				patchStatusLocal(id, target, written.version);
				setStatusConflict(null);
				void invalidateSellerProducts();
			} catch (e) {
				if (e instanceof ApiClientError && e.code === 9266 && meta) {
					setStatusConflict({
						product,
						target,
						reason: meta.operationReason,
						notifySeller: meta.notifySeller ?? true,
					});
					return;
				}
				setError(e instanceof Error ? e.message : "更新狀態失敗");
				if (target === "4004") void refetchOnboarding();
			} finally {
				setBusyId(null);
			}
		},
		[
			patchStatusLocal,
			invalidateSellerProducts,
			productRepo,
			refetchOnboarding,
		],
	);

	const confirmSetStatus = React.useCallback(
		async (
			product: SellerProductListItem,
			target: "4003" | "4004",
			initial?: { reason: string; notifySeller: boolean },
		) => {
			const publish = target === "4004";
			const decision = await scope.confirmMutation({
				title: publish ? "檢視變更並上架" : "檢視變更並下架",
				intent: `以 ADM 身分替「${targetStore}」${publish ? "上架" : "下架"}「${
					product.name || "未命名商品"
				}」`,
				hint: `請確認以下資訊無誤後執行${publish ? "上架" : "下架"}。`,
				reasonPlaceholder: publish
					? "例：協助完成新品上架"
					: "例：依賣家來信暫停販售",
				expectedVersion: product.version,
				confirmLabel: publish ? "確認上架" : "確認下架",
				...(initial
					? {
							initialReason: initial.reason,
							initialNotifySeller: initial.notifySeller,
						}
					: {}),
			});
			if (!decision.ok) return;
			await runSetStatus(product, target, decision.meta);
		},
		[runSetStatus, scope, targetStore],
	);

	const handleSetStatus = React.useCallback(
		(product: SellerProductListItem, target: "4003" | "4004") =>
			confirmSetStatus(product, target),
		[confirmSetStatus],
	);

	const handleConflictReload = React.useCallback(async () => {
		setStatusConflict(null);
		setError(null);
		await handleRefresh();
	}, [handleRefresh]);

	const handleConflictKeepMine = React.useCallback(async () => {
		const pending = statusConflict;
		if (!pending) return;
		setStatusConflict(null);
		setError(null);
		let latest: SellerProductListItem | undefined;
		try {
			const records = await reloadProducts();
			latest = records.find(
				(item) => String(item.id) === String(pending.product.id),
			);
		} catch (e) {
			setError(e instanceof Error ? e.message : "載入商品失敗");
			return;
		}
		if (!latest) {
			setError("這個商品已不在目前的清單中，請重新整理後再試。");
			return;
		}
		if (
			resolveShelfState(latest.status) === resolveShelfState(pending.target)
		) {
			setError(
				`「${latest.name || "未命名商品"}」目前已經是${
					pending.target === "4004" ? "上架" : "下架"
				}狀態 —— 賣家本人或另一位管理員剛完成了同樣的操作，這次不需要再送出。`,
			);
			return;
		}
		await confirmSetStatus(latest, pending.target, {
			reason: pending.reason,
			notifySeller: pending.notifySeller,
		});
	}, [confirmSetStatus, reloadProducts, statusConflict]);

	const handleDelete = React.useCallback(
		async (id: string, name: string) => {
			if (
				typeof window !== "undefined" &&
				!window.confirm(
					`確定要刪除「${name || "未命名商品"}」嗎？此動作無法復原。`,
				)
			) {
				return;
			}
			setBusyId(id);
			setDeletingId(id);
			setError(null);
			try {
				await productRepo.deleteProduct(id);
				setItems((prev) => prev.filter((p) => String(p.id) !== id));
				setSummaryItems((prev) => prev.filter((p) => String(p.id) !== id));
				setTotal((t) => Math.max(0, t - 1));
				setSummaryTotal((t) => Math.max(0, t - 1));
				void invalidateSellerProducts();
			} catch (e) {
				setError(e instanceof Error ? e.message : "刪除商品失敗");
			} finally {
				setBusyId(null);
				setDeletingId(null);
			}
		},
		[invalidateSellerProducts, productRepo],
	);

	React.useEffect(() => {
		void refresh();
	}, [refresh]);

	React.useEffect(() => {
		void refreshSummary();
	}, [refreshSummary]);

	const sellerStoreId =
		items.find((p) => p.owner_id)?.owner_id ??
		summaryItems.find((p) => p.owner_id)?.owner_id;
	React.useEffect(() => {
		if (delegated || !sellerStoreId) return;
		let alive = true;
		void fetchSellerSalesCounts(sellerStoreId).then((m) => {
			if (alive && m.size > 0) setSalesMap(m);
		});
		return () => {
			alive = false;
		};
	}, [delegated, sellerStoreId]);

	const visibleItems = React.useMemo(() => {
		const q = search.trim().toLowerCase();
		const filtered =
			statusFilter === "low_stock"
				? items.filter((p) => p.stock != null && p.stock <= 5)
				: items;
		if (!q) return filtered;
		return filtered.filter((p) => {
			const name = p.name?.toLowerCase() ?? "";
			return name.includes(q);
		});
	}, [items, search, statusFilter]);

	const [selectedIds, setSelectedIds] = React.useState<string[]>([]);
	const [batchBusy, setBatchBusy] = React.useState(false);
	const [batchResult, setBatchResult] = React.useState<{
		succeeded: number;
		failed: number;
		failures: { productId: string; name: string; code: number }[];
	} | null>(null);

	const toggleSelected = React.useCallback((id: string) => {
		setSelectedIds((prev) =>
			prev.includes(id) ? prev.filter((v) => v !== id) : [...prev, id],
		);
	}, []);

	const handleBatchUnpublish = React.useCallback(async () => {
		const commands = scope.delegatedCommands;
		if (!commands) return;
		const selected = items.filter(
			(p) => selectedIds.includes(String(p.id)) && p.version,
		);
		const targets = selected.map((p) => ({
			productId: String(p.id),
			expectedVersion: String(p.version),
		}));
		if (targets.length === 0) return;
		const decision = await scope.confirmMutation({
			title: "批次下架",
			intent: `以 ADM 身分替「${targetStore}」下架 ${targets.length} 項商品`,
			hint: "批次下架需先確認原因；整批共用同一個修改原因與通知設定。",
			reasonPlaceholder: "例：依賣家來信暫停整批販售",
			versionedItems: selected.map((p) => ({
				label: p.name || "未命名商品",
				version: String(p.version),
			})),
			confirmLabel: "確認批次下架",
		});
		if (!decision.ok || !decision.meta) return;
		setBatchBusy(true);
		setError(null);
		try {
			const result = await commands.batchUnpublishProducts(
				targets,
				decision.meta,
			);
			const nameById = new Map(
				selected.map((p) => [String(p.id), p.name || "未命名商品"]),
			);
			setBatchResult({
				succeeded: result.succeeded,
				failed: result.failed,
				failures: result.results
					.filter((entry) => !entry.ok)
					.map((entry) => ({
						productId: entry.productId,
						name: nameById.get(entry.productId) ?? entry.productId,
						code: entry.code,
					})),
			});
			setSelectedIds([]);
			await handleRefresh();
		} catch (e) {
			setError(e instanceof Error ? e.message : "批次下架失敗");
		} finally {
			setBatchBusy(false);
		}
	}, [handleRefresh, items, scope, selectedIds, targetStore]);

	const statCardCount = delegated ? 4 : 5;

	const hasMore = items.length < total;
	const listBooting = loading && items.length === 0;
	const knownTotal = summaryTotal || total;
	const totalKnown = !listBooting || summaryItems.length > 0;
	const summaryStats = React.useMemo(() => {
		if (delegated) {
			return delegatedProductKpi(delegatedTotals);
		}
		const source = summaryItems.length > 0 ? summaryItems : items;
		return {
			total: summaryTotal || total,
			active: source.filter((p) => isActiveStatus(p.status)).length,
			off: source.filter((p) => isOffStatus(p.status)).length,
			lowStock: source.filter((p) => p.stock != null && p.stock <= 5).length,
			draft: source.filter((p) => isDraftStatus(p.status)).length,
		};
	}, [delegated, delegatedTotals, items, summaryItems, summaryTotal, total]);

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
		(p: SellerProductListItem) => {
			const id = String(p.id);
			const productName = p.name || "未命名商品";
			const tags = normaliseHashtags(p.hashtags);
			const score = ratingValue(p);
			const sales = salesMap.get(id) ?? p.sales_count ?? "—";

			return (
				<>
					<div className="seller-mobile-disclosure__body">
						{delegated && (
							<div className="seller-mobile-disclosure__detail-row">
								<span>商品 ID</span>
								<Link
									href={`${delegatedProductRoot}/${encodeURIComponent(id)}/edit`}
								>
									{id}
								</Link>
							</div>
						)}
						{tags.length > 0 && (
							<ul
								className="seller-mobile-disclosure__facts m-0 list-none p-0"
								aria-label="商品標籤"
							>
								{tags.map((tag) => (
									<li className="seller-mobile-disclosure__fact" key={tag}>
										#{tag}
									</li>
								))}
							</ul>
						)}
						{!delegated && (
							<div className="seller-mobile-disclosure__detail-row">
								<span>評分</span>
								<RatingCell
									delegated={false}
									productName={productName}
									onOpen={() =>
										openReviews({
											id,
											name: productName,
											image: p.main_image,
										})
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
									<AppIcon name="chat" size={14} className="shrink-0" />
								</RatingCell>
							</div>
						)}
						<div className="seller-mobile-disclosure__detail-row">
							<span>分類</span>
							<strong>{p.category_name || "—"}</strong>
						</div>
						<div className="seller-mobile-disclosure__detail-row">
							<span>庫存</span>
							<strong>{p.stock ?? "—"}</strong>
						</div>
						{!delegated && (
							<div className="seller-mobile-disclosure__detail-row">
								<span>收藏</span>
								<strong>{p.favorite_count ?? "—"}</strong>
							</div>
						)}
						<div className="seller-mobile-disclosure__detail-row">
							<span>銷量</span>
							<strong>{sales}</strong>
						</div>
						{!delegated && (
							<div className="seller-mobile-disclosure__detail-row">
								<span>上架時間</span>
								<strong>{formatListedDate(p.created_at)}</strong>
							</div>
						)}
						<div className="seller-mobile-disclosure__detail-row">
							<span>上架狀態</span>
							<ShelfStatusControl
								status={p.status}
								statusLabel={p.status_label}
								busy={busyId === id && deletingId !== id}
								onToggle={
									deletingId === id || !canPublish
										? undefined
										: (target) => {
												handleSetStatus(p, target);
											}
								}
							/>
						</div>
					</div>

					<div className="seller-mobile-disclosure__actions">
						{delegated && canPublish && (
							<label className="inline-flex min-h-11 min-w-max flex-none cursor-pointer items-center gap-2 rounded-[var(--hkui-radius-md)] border border-[var(--hkui-divider)] px-3 text-sm font-semibold">
								<input
									type="checkbox"
									className="size-5"
									aria-label={`選取 ${productName}`}
									checked={selectedIds.includes(id)}
									onChange={() => toggleSelected(id)}
								/>
								<span>選取</span>
							</label>
						)}
						{delegated ? (
							<>
								<Link
									href={`${delegatedProductRoot}/${encodeURIComponent(id)}/edit`}
									className="seller-table__action"
									title={productRowActionHint(
										canWrite,
										resolveShelfState(p.status) === "active",
									)}
								>
									{productRowActionLabel(
										canWrite,
										resolveShelfState(p.status) === "active",
									)}
								</Link>
								<Link
									href={`${delegatedProductRoot}/${encodeURIComponent(id)}/preview`}
									className="seller-table__action"
									title="以買家視角預覽這個商品（不會送出任何變更）"
								>
									預覽
								</Link>
							</>
						) : (
							<>
								<RowEditButton
									id={p.id}
									status={p.status}
									productName={productName}
									onOpen={() => openEdit(id)}
								/>
								<RowDeleteButton
									status={p.status}
									busy={busyId === id}
									deleting={deletingId === id}
									productName={productName}
									onDelete={() => handleDelete(id, p.name || "")}
								/>
							</>
						)}
					</div>
				</>
			);
		},
		[
			busyId,
			canPublish,
			canWrite,
			delegated,
			delegatedProductRoot,
			deletingId,
			handleDelete,
			handleSetStatus,
			openEdit,
			openReviews,
			salesMap,
			selectedIds,
			toggleSelected,
		],
	);

	return (
		<SellerPageShell
			className="seller-products"
			title="商品管理"
			subtitle={
				delegated
					? delegatedProductsSubtitle(canWrite, canPublish)
					: `總共 ${totalKnown ? knownTotal.toLocaleString() : "—"} 件商品`
			}
			actions={
				<>
					<Button
						type="button"
						className="seller-orders__btn"
						onClick={() => void handleRefresh()}
						disabled={loading}
						isLoading={loading}
						loadingLabel="重新整理中…"
					>
						<AppIcon name="refresh" size={14} />
						<span className="inline-block min-w-[4em] text-center">
							重新整理
						</span>
					</Button>

					{delegated && canWrite && (
						<Link
							href={`${delegatedProductRoot}/new`}
							data-hkui-button=""
							className="seller-orders__btn seller-orders__btn--primary"
						>
							＋ 上架新商品
						</Link>
					)}
					{!delegated && (
						<Link
							href="/seller-center/products/new"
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
				className={`seller-inventory__stats seller-summary-rail seller-summary-rail--compact-phone${
					statCardCount === 5 ? " seller-inventory__stats--5" : ""
				}`}
				role="tablist"
				aria-label="商品狀態篩選"
				aria-orientation="horizontal"
				onKeyDown={handleSummaryTabKeyDown}
			>
				<SummaryStatCard
					label="總商品數"
					value={formatNullableCount(summaryStats.total)}
					tint="primary"
					icon={<IconBoxes />}
					active={statusFilter === undefined}
					tabIndex={statusFilter === undefined ? 0 : -1}
					onClick={() => setStatusFilter(undefined)}
				/>

				<SummaryStatCard
					label={
						delegated ? PRODUCT_STATUS_LABEL[ProductStatus.ACTIVE] : "上架中"
					}
					value={formatNullableCount(summaryStats.active)}
					tint="info"
					icon={<IconCheck />}
					active={statusFilter === "4004"}
					tabIndex={statusFilter === "4004" ? 0 : -1}
					onClick={() => setStatusFilter("4004")}
				/>

				<SummaryStatCard
					label={
						delegated ? PRODUCT_STATUS_LABEL[ProductStatus.INACTIVE] : "下架中"
					}
					value={formatNullableCount(summaryStats.off)}
					tint="accent"
					icon={<IconHidden />}
					active={statusFilter === "4003"}
					tabIndex={statusFilter === "4003" ? 0 : -1}
					onClick={() => setStatusFilter("4003")}
				/>

				{!delegated && (
					<SummaryStatCard
						label="庫存預警"
						value={formatNullableCount(summaryStats.lowStock)}
						tint="accent"
						icon={<IconAlert />}
						active={statusFilter === "low_stock"}
						tabIndex={statusFilter === "low_stock" ? 0 : -1}
						onClick={() => setStatusFilter("low_stock")}
					/>
				)}
				<SummaryStatCard
					label={delegated ? PRODUCT_STATUS_LABEL[ProductStatus.DRAFT] : "草稿"}
					value={formatNullableCount(summaryStats.draft)}
					tint="secondary"
					icon={<IconDraft />}
					active={statusFilter === "4001"}
					tabIndex={statusFilter === "4001" ? 0 : -1}
					onClick={() => setStatusFilter("4001")}
				/>
			</div>
			<section className="seller-products__panel">
				<div className="seller-products__toolbar">
					<div className="seller-products__toolbar-title" aria-live="polite">
						顯示 {listBooting ? "—" : visibleItems.length.toLocaleString()} 件
					</div>
					<div className="seller-orders__search">
						<IconSearch />
						<input
							className="seller-products__search-input"
							type="search"
							value={search}
							onChange={(e) => setSearch(e.target.value)}
							placeholder="搜尋商品名稱或 SKU..."
							aria-label="搜尋商品"
						/>
					</div>
				</div>

				{delegated && canPublish && selectedIds.length > 0 && (
					<div className="adm-batch-bar">
						<div className="adm-batch-bar__lead">
							<AppIcon name="check" size={18} fill />
							<strong>已選取 {selectedIds.length} 項</strong>
							<span>以管理員身分操作</span>
						</div>
						<div className="adm-batch-bar__actions">
							<span>批次下架需先確認原因</span>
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

				{delegated && batchResult && (
					<div
						className={`adm-batch-result${
							batchResult.failed > 0 ? " adm-batch-result--failed" : ""
						}`}
						role={batchResult.failed > 0 ? "alert" : "status"}
					>
						{batchResult.failed > 0 ? (
							<AppIcon name="danger" size={18} className="shrink-0" />
						) : (
							<AppIcon name="check" size={18} className="shrink-0" />
						)}
						<div className="adm-batch-result__text">
							<strong>
								{batchResult.succeeded + batchResult.failed} 筆中{" "}
								{batchResult.succeeded} 成功、{batchResult.failed} 失敗
							</strong>
							{batchResult.failures.length > 0 && (
								<ul className="adm-batch-result__failures">
									{batchResult.failures.map((entry) => (
										<li key={entry.productId}>
											{entry.name}：{delegatedBatchFailureText(entry.code)}
										</li>
									))}
								</ul>
							)}
						</div>
					</div>
				)}

				{statusConflict && (
					<div className="adm-conflict" role="alert">
						<div className="adm-conflict__text">
							<strong>
								「{statusConflict.product.name || "未命名商品"}
								」已被更新（版本衝突）
							</strong>
							<span>
								{
									"賣家本人或另一位管理員在這段期間改過它，系統不會覆寫較新的內容。你可以只把清單對齊最新版本，或保留剛才填的原因、以最新版本再確認一次。"
								}
							</span>
						</div>
						<div className="adm-conflict__actions">
							<Button
								type="button"
								variant="bordered"
								size="sm"
								className="adm-quiet-button"
								onClick={() => void handleConflictReload()}
							>
								重新載入最新版本
							</Button>
							<Button
								type="button"
								color="primary"
								size="sm"
								onClick={() => void handleConflictKeepMine()}
							>
								複製我的內容
							</Button>
						</div>
					</div>
				)}

				{error && (
					<p className="seller-products__error" role="alert">
						{error}
					</p>
				)}

				<div className="seller-orders__card seller-products__card seller-mobile-disclosure-desktop">
					{delegated && (
						<p className="adm-products__scroll-hint">
							<AppIcon name="arrow-right" size={14} className="shrink-0" />
							表格比畫面寬，請左右捲動查看「狀態」欄；「操作」已固定在右側
						</p>
					)}
					<ScrollableTableRegion label="商品表格">
						<table
							className={`seller-orders__table seller-products-table${
								delegated ? " seller-products-table--delegated" : ""
							}${canPublish ? "" : " seller-products-table--noselect"}`}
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
													{...(delegated
														? {
																checked:
																	visibleItems.length > 0 &&
																	selectedIds.length === visibleItems.length,
																onChange: (
																	e: React.ChangeEvent<HTMLInputElement>,
																) =>
																	setSelectedIds(
																		e.target.checked
																			? visibleItems.map((p) => String(p.id))
																			: [],
																	),
															}
														: {})}
												/>
											</label>
										</th>
									)}

									{delegated && <th>商品 ID</th>}
									<th>商品</th>

									{!delegated && <th>評分</th>}
									<th>分類</th>
									<th>價格</th>
									<th>庫存</th>
									{!delegated && <th>收藏</th>}
									<th>銷量</th>
									{!delegated && <th>上架時間</th>}
									<th>狀態</th>
									<th>操作</th>
								</tr>
							</thead>
							<tbody>
								{listBooting ? (
									<SellerProductsSkeletonRows
										rows={6}
										delegated={delegated}
										canPublish={canPublish}
									/>
								) : visibleItems.length === 0 ? (
									<tr>
										<td
											colSpan={(delegated ? 8 : 10) + (canPublish ? 1 : 0)}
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
									visibleItems.map((p) => (
										<tr
											key={String(p.id)}
											className={
												delegated
													? "seller-products-table__row"
													: "seller-products-table__row cursor-pointer"
											}
											onClick={
												delegated
													? undefined
													: (e) =>
															openDrawerOnPlainClick(e, () =>
																openEdit(String(p.id)),
															)
											}
										>
											{canPublish && (
												// biome-ignore lint/a11y/useKeyWithClickEvents: stops the row click from opening the drawer when toggling the checkbox; the checkbox stays keyboard-accessible.
												<td
													className="seller-products-table__check"
													data-label="選取"
													onClick={(e) => e.stopPropagation()}
												>
													<label className="seller-products-table__check-hit">
														<input
															type="checkbox"
															aria-label={`選取 ${p.name || "未命名商品"}`}
															{...(delegated
																? {
																		checked: selectedIds.includes(String(p.id)),
																		onChange: () =>
																			toggleSelected(String(p.id)),
																	}
																: {})}
														/>
													</label>
												</td>
											)}
											{delegated && (
												<td
													className="seller-products-table__muted"
													data-label="商品 ID"
												>
													<Link
														href={`${delegatedProductRoot}/${encodeURIComponent(String(p.id))}/edit`}
														className="adm-products__id"
													>
														{String(p.id)}
													</Link>
												</td>
											)}
											<td data-label="商品">
												<ProductNameCell
													delegated={delegated}
													href={`/seller-center/products/${p.id}/edit`}
													onOpen={() => openEdit(String(p.id))}
												>
													<span className="seller-products-table__thumb">
														{p.main_image ? (
															// biome-ignore lint/performance/noImgElement: Seller product images may be remote API URLs.
															<img
																src={ossImageUrl(p.main_image, "productThumb")}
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
														<strong>{p.name || "未命名商品"}</strong>
														{(() => {
															const tags = normaliseHashtags(p.hashtags);
															return tags.length > 0 ? (
																<small className="seller-products-table__tags">
																	{tags.map((t) => `#${t}`).join(" ")}
																</small>
															) : null;
														})()}
													</span>
												</ProductNameCell>
											</td>
											{!delegated && (
												// biome-ignore lint/a11y/useKeyWithClickEvents: stops the row click from opening the edit drawer; the 評論 button stays keyboard-accessible.
												<td
													className="seller-products-table__muted"
													data-label="評分"
													onClick={(e) => e.stopPropagation()}
												>
													<RatingCell
														delegated={delegated}
														productName={p.name || "未命名商品"}
														onOpen={() =>
															openReviews({
																id: String(p.id),
																name: p.name || "未命名商品",
																image: p.main_image,
															})
														}
													>
														{(() => {
															const score = ratingValue(p);
															return score != null ? (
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
															);
														})()}
														{delegated ? null : (
															<AppIcon
																name="chat"
																size={14}
																className="shrink-0"
															/>
														)}
													</RatingCell>
												</td>
											)}
											<td
												className="seller-products-table__muted"
												data-label="分類"
											>
												{p.category_name || "—"}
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
												{p.stock ?? "—"}
											</td>
											{!delegated && (
												<td
													className="seller-products-table__muted"
													data-label="收藏"
												>
													{p.favorite_count ?? "—"}
												</td>
											)}
											<td
												className="seller-products-table__strong"
												data-label="銷量"
											>
												{salesMap.get(String(p.id)) ?? p.sales_count ?? "—"}
											</td>
											{!delegated && (
												<td
													className="seller-products-table__muted"
													data-label="上架時間"
												>
													{formatListedDate(p.created_at)}
												</td>
											)}
											{/* biome-ignore lint/a11y/useKeyWithClickEvents: stops the row click from opening the drawer when toggling 上下架; the toggle stays keyboard-accessible. */}
											<td
												data-label="狀態"
												onClick={(e) => e.stopPropagation()}
											>
												<ShelfStatusControl
													status={p.status}
													statusLabel={p.status_label}
													busy={
														busyId === String(p.id) &&
														deletingId !== String(p.id)
													}
													onToggle={
														deletingId === String(p.id) || !canPublish
															? undefined
															: (target) => {
																	handleSetStatus(p, target);
																}
													}
												/>
											</td>
											{delegated ? (
												<td data-label="操作">
													<div className="adm-products__actions">
														<Link
															href={`${delegatedProductRoot}/${encodeURIComponent(String(p.id))}/edit`}
															className="seller-table__action"
															title={productRowActionHint(
																canWrite,
																resolveShelfState(p.status) === "active",
															)}
														>
															{productRowActionLabel(
																canWrite,
																resolveShelfState(p.status) === "active",
															)}
														</Link>

														<Link
															href={`${delegatedProductRoot}/${encodeURIComponent(String(p.id))}/preview`}
															className="seller-table__action"
															title="以買家視角預覽這個商品（不會送出任何變更）"
														>
															預覽
														</Link>
													</div>
												</td>
											) : (
												// biome-ignore lint/a11y/useKeyWithClickEvents: stops the row click from opening the drawer when using 編輯/刪除; both stay keyboard-accessible.
												<td
													data-label="操作"
													onClick={(e) => e.stopPropagation()}
												>
													<div className="seller-products-table__actions">
														<RowEditButton
															id={p.id}
															status={p.status}
															productName={p.name || "未命名商品"}
															onOpen={() => openEdit(String(p.id))}
														/>
														<RowDeleteButton
															status={p.status}
															busy={busyId === String(p.id)}
															deleting={deletingId === String(p.id)}
															productName={p.name || "未命名商品"}
															onDelete={() =>
																handleDelete(String(p.id), p.name || "")
															}
														/>
													</div>
												</td>
											)}
										</tr>
									))
								)}
							</tbody>
						</table>
					</ScrollableTableRegion>

					{hasMore && !search && statusFilter !== "low_stock" && (
						<div className="seller-orders__more">
							<Button
								variant="bordered"
								color="default"
								size="sm"
								onClick={loadMore}
								disabled={loadingMore}
								isLoading={loadingMore}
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
				) : visibleItems.length === 0 ? (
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
							items={visibleItems}
							getKey={productDisclosureKey}
							getSummary={productDisclosureSummary}
							renderDetails={renderMobileProductDetails}
							ariaLabel="商品清單"
							resetKey={`${String(statusFilter ?? "all")}:${search}`}
						/>
						{hasMore && !search && statusFilter !== "low_stock" && (
							<div className="seller-mobile-disclosure-list">
								<div className="seller-orders__more">
									<Button
										variant="bordered"
										color="default"
										size="sm"
										onClick={loadMore}
										disabled={loadingMore}
										isLoading={loadingMore}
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

			{!delegated && (
				<ProductEditDrawer
					key={editProductId ?? "closed"}
					productId={editProductId}
					expanded={editExpanded}
					onClose={closeEdit}
					onToggleExpanded={toggleEditExpanded}
					onMutated={handleRefresh}
					onPublishFailed={() => void refetchOnboarding()}
				/>
			)}
			{!delegated && (
				<ProductReviewsDrawer target={reviewsTarget} onClose={closeReviews} />
			)}
		</SellerPageShell>
	);
}

function productDisclosureKey(product: SellerProductListItem): string {
	return String(product.id);
}

function productDisclosureSummary(
	product: SellerProductListItem,
): SellerMobileDisclosureSummary {
	const name = product.name || "未命名商品";
	return {
		label: `商品「${name}」`,
		leading: product.main_image ? (
			// biome-ignore lint/performance/noImgElement: Seller product images may be remote API URLs.
			<img
				src={ossImageUrl(product.main_image, "productThumb")}
				alt=""
				loading="lazy"
			/>
		) : (
			<PostImageIcon size={18} />
		),
		title: name,
		meta: priceSummaryText(product),
		status: (
			<ShelfStatusControl
				status={product.status}
				statusLabel={product.status_label}
			/>
		),
	};
}

function ProductNameCell({
	delegated,
	href,
	onOpen,
	children,
}: {
	delegated: boolean;
	href: string;
	onOpen: () => void;
	children: React.ReactNode;
}) {
	if (delegated) {
		return <span className="seller-products-table__product">{children}</span>;
	}
	return (
		<Link
			href={href}
			className="seller-products-table__product"
			onClick={(e) => openDrawerOnPlainClick(e, onOpen)}
		>
			{children}
		</Link>
	);
}

function RatingCell({
	delegated,
	productName,
	onOpen,
	children,
}: {
	delegated: boolean;
	productName: string;
	onOpen: () => void;
	children: React.ReactNode;
}) {
	if (delegated) {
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

function priceRange(lo?: string, hi?: string, single?: string) {
	if (lo && hi && lo !== hi) return `NT$ ${lo} - ${hi}`;
	const v = single ?? lo ?? hi;
	return v ? `NT$ ${v}` : null;
}

function priceSummaryText(p: SellerProductListItem): string {
	return priceRange(p.price_min, p.price_max, p.price) ?? "NT$ -";
}

function priceDisplay(p: SellerProductListItem) {
	const main = priceSummaryText(p);
	const onSale = Boolean(p.sale_price_min || p.sale_price_max);
	const list = onSale ? priceRange(p.list_price_min, p.list_price_max) : null;
	return (
		<>
			<span>{main}</span>
			{list && list !== main && (
				<small className="seller-products-table__price-strike">{list}</small>
			)}
		</>
	);
}

function normaliseHashtags(
	raw: SellerProductListItem["hashtags"],
	limit = 3,
): string[] {
	if (!Array.isArray(raw)) return [];
	const out: string[] = [];
	const seen = new Set<string>();
	for (const tag of raw) {
		const name = typeof tag === "string" ? tag : (tag?.name ?? "");
		const trimmed = name.trim().replace(/^#/, "");
		if (!trimmed || seen.has(trimmed)) continue;
		seen.add(trimmed);
		out.push(trimmed);
		if (out.length >= limit) break;
	}
	return out;
}

function ratingValue(p: SellerProductListItem): number | null {
	const n = Number(p.rating);
	return Number.isFinite(n) && n > 0 ? n : null;
}

function formatListedDate(value?: number | string) {
	if (value == null || value === "") return "—";
	let ms: number;
	if (typeof value === "number") {
		ms = value < 1e12 ? value * 1000 : value;
	} else if (/^\d+$/.test(value)) {
		const n = Number(value);
		ms = n < 1e12 ? n * 1000 : n;
	} else {
		ms = Date.parse(value);
	}
	if (!Number.isFinite(ms)) return "—";
	return formatTaipeiDate(ms) || "—";
}

function isActiveStatus(status?: string | number) {
	const k = status == null ? "" : String(status);
	return k === "4004" || k === "1";
}

function isDraftStatus(status?: string | number) {
	const k = status == null ? "" : String(status);
	return k === "4001" || k === "0";
}

function isOffStatus(status?: string | number) {
	const k = status == null ? "" : String(status);
	return k === "4003" || k === "2";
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

function RowEditButton({
	id,
	status,
	productName,
	onOpen,
}: {
	id: string | number;
	status?: string | number;
	productName: string;
	onOpen: () => void;
}) {
	const locked = resolveShelfState(status) === "active";

	if (locked) {
		return (
			<span
				className="seller-products-table__edit-locked"
				role="img"
				aria-label={`${productName} 上架中無法編輯，請先下架`}
				title="上架中無法編輯，請先下架"
			>
				<AppIcon name="edit" size={16} />
				<LockGlyph />
			</span>
		);
	}

	return (
		<Link
			href={`/seller-center/products/${id}/edit`}
			aria-label={`編輯 ${productName}`}
			onClick={(e) => openDrawerOnPlainClick(e, onOpen)}
		>
			<AppIcon name="edit" size={16} />
		</Link>
	);
}

function LockGlyph() {
	return <AppIcon name="lock" className="seller-products-table__lock" />;
}

function RowDeleteButton({
	status,
	busy,
	deleting,
	productName,
	onDelete,
}: {
	status?: string | number;
	busy: boolean;
	deleting: boolean;
	productName: string;
	onDelete: () => void;
}) {
	const k = status == null ? "" : String(status);
	const canDelete = k === "4001" || k === "0" || k === "4003" || k === "2";

	if (!canDelete) return null;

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
