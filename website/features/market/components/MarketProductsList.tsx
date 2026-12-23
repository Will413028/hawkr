"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import EmptyStatePanel from "@/components/shared/EmptyStatePanel";
import Link from "@/components/shared/Link";
import MasonryGrid from "@/components/shared/MasonryGrid";
import { ProductGridSkeleton } from "@/components/shared/RouteLoadingSkeleton";
import Button from "@/components/ui/Button";
import MarketProductCard from "@/features/market/components/MarketProductCard";
import { MARKET_PRODUCT_GRID_BREAKPOINTS } from "@/features/market/components/marketProductGridBreakpoints";
import { trackViewItemList } from "@/lib/analytics/events";
import type { ListTotal } from "@/lib/catalog/public";
import { useHydrationSafeClientRender } from "@/lib/hooks/useHydrationSafeClientRender";
import {
	readLoadMoreUrlToken,
	writeLoadMoreUrlToken,
} from "@/lib/hooks/useLoadMoreList";
import { useMarketProducts } from "@/lib/hooks/useMarketProducts";
import type { MarketFetchParams } from "@/lib/market/listFilters";
import {
	MARKET_LIST_SNAPSHOT_VERSION,
	type MarketListSnapshot,
	marketListSnapshotForInitialRender,
	peekMarketListSnapshot,
	saveMarketListSnapshot,
	takeMarketListSnapshot,
} from "@/lib/market/listSnapshot";
import type { MarketProductItem } from "@/lib/market/types";
import { useAppUiStore } from "@/lib/state/app-ui-store";
import { useLoginRequiredOverlay } from "@/lib/state/use-login-required-overlay";

export type { MarketProductItem } from "@/lib/market/types";

export interface SortLink {
	value: string;
	label: string;
	href: string;
}

interface MarketProductsListProps {
	products: MarketProductItem[];

	sortLinks: SortLink[];
	currentSort: string;

	isFollowMode?: boolean;
	hasActiveFilters?: boolean;

	fetchParams: MarketFetchParams;

	pageSize: number;

	initialDone: boolean;
	initialNextPageToken?: string;
	initialTotal?: ListTotal;

	seedInitialData?: boolean;

	previewMode?: boolean;
}

export default function MarketProductsList({
	products: initialProducts,
	sortLinks,
	currentSort,
	isFollowMode = false,
	hasActiveFilters = false,
	fetchParams,
	pageSize,
	initialDone,
	initialNextPageToken,
	initialTotal,
	seedInitialData = true,
	previewMode = false,
}: MarketProductsListProps) {
	const [hydrated, setHydrated] = React.useState(false);
	React.useEffect(() => setHydrated(true), []);
	const hydrationSafeClientRender = useHydrationSafeClientRender();

	const [restored, setRestored] = React.useState<MarketListSnapshot | null>(
		() =>
			marketListSnapshotForInitialRender(hydrationSafeClientRender, () =>
				previewMode
					? null
					: peekMarketListSnapshot(
							window.location.pathname + window.location.search,
						),
			),
	);
	const [originToken, setOriginToken] = React.useState(() =>
		restored
			? restored.originToken
			: hydrationSafeClientRender && !previewMode
				? readLoadMoreUrlToken()
				: "",
	);
	const fetchKey = JSON.stringify(fetchParams);
	const originFetchKeyRef = React.useRef(fetchKey);
	React.useLayoutEffect(() => {
		if (previewMode || originFetchKeyRef.current === fetchKey) return;
		originFetchKeyRef.current = fetchKey;
		writeLoadMoreUrlToken("");
		setOriginToken("");
	}, [fetchKey, previewMode]);
	const snapshotConsumedRef = React.useRef(false);
	React.useLayoutEffect(() => {
		if (previewMode || snapshotConsumedRef.current) return;
		snapshotConsumedRef.current = true;
		const snapshot = takeMarketListSnapshot(
			window.location.pathname + window.location.search,
		);
		if (restored) return;
		if (snapshot) {
			setRestored(snapshot);
			setOriginToken(snapshot.originToken);
			return;
		}
		setOriginToken(readLoadMoreUrlToken());
	}, [previewMode, restored]);

	const {
		products,
		nextPageToken,
		total,
		originFailed,
		done,
		loading,
		initialLoading,
		failed,
		retry,
		followGate,
		loadMore,
		refreshing,
		hasPendingFresh,
		pendingNewCount,
		applyPendingFresh,
	} = useMarketProducts({
		initialProducts,
		initialDone,
		initialNextPageToken,
		initialTotal,
		pageSize,
		fetchParams,
		restoredSnapshot: restored,
		originToken,
		syncUrl: !previewMode,
		seedInitialData,
		enableActivationRefresh:
			!previewMode &&
			!isFollowMode &&
			!hasActiveFilters &&
			currentSort === "推薦",
		enableScopedActivationRefresh: !previewMode,
	});
	React.useEffect(() => {
		if (!restored) return;
		lastTrackedCountRef.current = restored.products.length;
		const targetY = restored.scrollY;
		let raf = 0;
		let frames = 0;
		let settled = 0;
		const pin = () => {
			const root = document.documentElement;
			const previousBehavior = root.style.scrollBehavior;
			root.style.scrollBehavior = "auto";
			window.scrollTo(0, targetY);
			root.style.scrollBehavior = previousBehavior;
			frames += 1;
			settled = Math.abs(window.scrollY - targetY) < 2 ? settled + 1 : 0;
			if ((settled >= 3 && frames > 4) || frames > 60) {
				window.dispatchEvent(new Event("hk:market-list-restored"));
				return;
			}
			raf = window.requestAnimationFrame(pin);
		};
		raf = window.requestAnimationFrame(pin);
		return () => window.cancelAnimationFrame(raf);
	}, [restored]);

	React.useEffect(() => {
		if (!originFailed) return;
		writeLoadMoreUrlToken("");
		setOriginToken("");
	}, [originFailed]);

	const snapshotStateRef = React.useRef({
		products,
		nextPageToken,
		originToken,
		total,
	});
	snapshotStateRef.current = { products, nextPageToken, originToken, total };
	React.useEffect(() => {
		const onClickCapture = (event: MouseEvent) => {
			if (
				event.defaultPrevented ||
				event.button !== 0 ||
				event.altKey ||
				event.ctrlKey ||
				event.metaKey ||
				event.shiftKey
			) {
				return;
			}
			if (!(event.target instanceof Element)) return;
			const anchor = event.target.closest<HTMLAnchorElement>("a[href]");
			if (!anchor) return;
			const href = anchor.getAttribute("href") ?? "";
			const isDetailNav = /^\/(products|sellers)\//.test(href);
			const isTabNav = href === "/" || href === "/feed" || href === "/search";
			if (!isDetailNav && !isTabNav) return;
			const { products, nextPageToken, originToken, total } =
				snapshotStateRef.current;
			if (products.length === 0) return;
			saveMarketListSnapshot({
				version: MARKET_LIST_SNAPSHOT_VERSION,
				key: window.location.pathname + window.location.search,
				products,
				nextPageToken,
				originToken,
				...(total ? { total } : {}),
				scrollY: window.scrollY,
			});
		};
		if (previewMode) return undefined;
		document.addEventListener("click", onClickCapture, true);
		return () => document.removeEventListener("click", onClickCapture, true);
	}, [previewMode]);

	const visibleProducts = products;

	const listContext = React.useMemo(() => {
		const id = isFollowMode
			? "followed_sellers"
			: fetchParams.keyword
				? "search"
				: fetchParams.categoryIds?.length
					? `category_${fetchParams.categoryIds.join(",")}`
					: "market_products";
		const name = isFollowMode
			? "追蹤中商家"
			: fetchParams.keyword
				? "搜尋結果"
				: "Hawkr 市集";
		return { listId: id, listName: name };
	}, [isFollowMode, fetchParams.keyword, fetchParams.categoryIds]);

	const lastTrackedCountRef = React.useRef(0);
	React.useEffect(() => {
		if (previewMode) return;
		if (products.length <= lastTrackedCountRef.current) {
			lastTrackedCountRef.current = products.length;
			return;
		}
		const fresh = products.slice(lastTrackedCountRef.current);
		lastTrackedCountRef.current = products.length;
		trackViewItemList(fresh, listContext);
	}, [products, listContext, previewMode]);

	const t = useTranslations("market.follow");
	const tFilters = useTranslations("market.filters");
	const loginPayload = React.useMemo(
		() => ({
			title: t("guestTitle"),
			description: t("guestDescription"),
			actionLabel: t("guestAction"),
		}),
		[t],
	);
	const openLoginRequired = useLoginRequiredOverlay(loginPayload);
	const tRole = useTranslations("roleSwitch");
	const openSwitchToBuyer = useAppUiStore((state) => state.openSwitchToBuyer);
	const followPending =
		isFollowMode && (followGate === "checking" || initialLoading);
	const followBlocked =
		isFollowMode &&
		(followGate === "guest" ||
			followGate === "switchRole" ||
			followGate === "unavailable" ||
			failed);
	const followEmpty =
		isFollowMode &&
		!followBlocked &&
		!initialLoading &&
		!loading &&
		visibleProducts.length === 0;
	const initialPending =
		!isFollowMode &&
		!previewMode &&
		initialLoading &&
		visibleProducts.length === 0;

	return (
		<>
			<span data-hk-market-products-hydrated={hydrated} hidden />
			{hydrated && !followPending && !initialPending ? (
				<span data-hk-tab-content-ready="market" hidden />
			) : null}
			<span
				data-hk-market-background-refresh={refreshing ? "true" : "false"}
				hidden
			/>
			{hasPendingFresh ? (
				<div
					className="pointer-events-none fixed left-1/2 top-[calc(var(--site-nav-height,72px)+10px)] z-40 -translate-x-1/2"
					aria-live="polite"
				>
					<Button
						className="pointer-events-auto shadow-lg"
						variant="solid"
						color="primary"
						radius="full"
						onClick={applyPendingFresh}
						aria-label={
							pendingNewCount > 0
								? `顯示 ${pendingNewCount} 件新上架商品並回到頂端`
								: "套用最新商品內容並回到頂端"
						}
					>
						{pendingNewCount > 0
							? `有 ${pendingNewCount} 件新品上架`
							: "商品內容已更新"}
					</Button>
				</div>
			) : null}
			<header className="flex flex-wrap items-center justify-between gap-3 py-1.5">
				<p className="m-0 text-sm text-hk-muted">
					{isFollowMode
						? "追蹤商家的商品"
						: initialPending
							? "商品載入中…"
							: total
								? tFilters(
										total.isLowerBound ? "totalCountOver" : "totalCount",
										{
											count: total.size,
										},
									)
								: null}
				</p>
				{isFollowMode ? null : (
					<nav className="market-list-main__sort" aria-label="排序">
						<span aria-hidden="true">排序：</span>
						{sortLinks.map((opt) =>
							previewMode ? (
								// biome-ignore lint/a11y/useValidAnchor: preview mode no-op
								<a
									key={opt.value}
									href="#"
									data-active={opt.value === currentSort}
									aria-disabled="true"
									onClick={(e) => e.preventDefault()}
									style={{ cursor: "not-allowed" }}
								>
									{opt.label}
								</a>
							) : (
								<Link
									key={opt.value}
									href={opt.href}
									scroll={false}
									data-active={opt.value === currentSort}
									aria-current={opt.value === currentSort ? "page" : undefined}
								>
									{opt.label}
								</Link>
							),
						)}
					</nav>
				)}
			</header>

			{followPending || initialPending ? (
				<ProductGridSkeleton />
			) : followBlocked ? (
				<div className="col-[1/-1] flex flex-col items-center gap-[var(--hkui-space-4)]">
					<EmptyStatePanel
						className="min-h-[360px] bg-transparent! border-transparent!"
						icon="box"
						title={
							followGate === "guest"
								? t("guestTitle")
								: followGate === "switchRole"
									? t("switchRoleTitle")
									: t("errorTitle")
						}
						description={
							followGate === "guest"
								? t("guestDescription")
								: followGate === "switchRole"
									? t("switchRoleDescription")
									: t("errorDescription")
						}
						iconSize={128}
					/>
					{followGate === "guest" ? (
						<Button
							variant="solid"
							color="primary"
							onClick={() => openLoginRequired()}
						>
							{t("guestAction")}
						</Button>
					) : followGate === "switchRole" ? (
						<Button
							variant="solid"
							color="primary"
							onClick={() => openSwitchToBuyer(() => {})}
						>
							{tRole("switchToBuyer")}
						</Button>
					) : failed ? (
						<Button variant="bordered" onClick={() => void retry()}>
							{t("retry")}
						</Button>
					) : null}
				</div>
			) : followEmpty ? (
				<EmptyStatePanel
					className="col-[1/-1] min-h-[360px] bg-transparent! border-transparent!"
					icon="box"
					title="追蹤的商家目前沒有上架的商品"
					description="回到「推薦」看看，或追蹤更多商家來豐富這份清單。"
					iconSize={128}
				/>
			) : visibleProducts.length === 0 ? (
				hasActiveFilters ? (
					<EmptyStatePanel
						className="col-[1/-1] min-h-[360px] bg-transparent! border-transparent!"
						icon="box"
						title="目前沒有符合條件的商品"
						description="換個分類、價格範圍或搜尋關鍵字再試一次。"
						iconSize={128}
					/>
				) : (
					<EmptyStatePanel
						className="col-[1/-1] min-h-[360px] bg-transparent! border-transparent!"
						icon="box"
						title="目前沒有上架商品"
						description="商品準備好後會出現在這裡。"
						iconSize={128}
					/>
				)
			) : (
				<MasonryGrid
					breakpoints={MARKET_PRODUCT_GRID_BREAKPOINTS}
					className="market-product-grid"
					items={visibleProducts}
					getKey={(product) => product.id}
					renderItem={(product, index) => (
						<MarketProductCard
							product={product}
							priority={index === 0}
							imageLoading={index < 4 ? "eager" : "lazy"}
							listContext={listContext}
							index={index}
							previewMode={previewMode}
						/>
					)}
				/>
			)}
			{!done && visibleProducts.length > 0 ? (
				<div className="flex min-h-20 items-center justify-center py-6">
					<Button
						variant="bordered"
						color="primary"
						radius="full"
						isLoading={loading}
						loadingLabel="載入商品中…"
						onClick={() => void loadMore()}
					>
						載入更多商品
					</Button>
				</div>
			) : null}
			{done && visibleProducts.length > 0 ? (
				<p className="mt-6 mb-2 text-center text-[0.8125rem] tracking-[0.04em] text-foreground-soft">
					— 已經到底了 —
				</p>
			) : null}
		</>
	);
}
