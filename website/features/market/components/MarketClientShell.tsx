"use client";

import { useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import Link from "@/components/shared/Link";
import FeedStories, {
	FEED_TABS,
	type StoryTabKey,
} from "@/features/feed/components/FeedStories";
import type { StoryItem } from "@/features/feed/components/StoryRail";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import {
	FIRST_MARKET_PAGE,
	fetchMarketProductsPage,
	marketProductsListQueryKey,
	nextMarketProductsPage,
} from "@/lib/hooks/useMarketProducts";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { followGate } from "@/lib/market/followGate";
import {
	FOLLOW_FETCH_PARAMS,
	type MarketFetchParams,
} from "@/lib/market/listFilters";
import { updateUrlParams } from "@/lib/navigation/url-params";

interface MarketClientShellProps {
	stories: StoryItem[];

	sidebar: React.ReactNode;

	productGrid: React.ReactNode;

	currentTab: StoryTabKey;

	fetchParams?: MarketFetchParams;
	pageSize?: number;

	previewMode?: boolean;
	sortLinks: Array<{ value: string; label: string; href: string }>;
	currentSort: string;
}

export default function MarketClientShell({
	stories,
	sidebar,
	productGrid,
	currentTab,
	fetchParams,
	pageSize,
	previewMode = false,
	sortLinks,
	currentSort,
}: MarketClientShellProps) {
	const queryClient = useQueryClient();
	const { accountId, activeRole } = useQueryIdentity();
	const status = useAccountStatus();
	const isFollowTab = currentTab === "follow";
	const setTab = React.useCallback((value: string | null) => {
		updateUrlParams({ tab: value });
	}, []);

	const prefetchFollowProducts = React.useCallback(async () => {
		if (
			previewMode ||
			!fetchParams ||
			!pageSize ||
			followGate(status, activeRole) !== "ready"
		) {
			return;
		}
		await queryClient.prefetchInfiniteQuery({
			queryKey: marketProductsListQueryKey(
				FOLLOW_FETCH_PARAMS,
				pageSize,
				accountId,
			),
			queryFn: ({ pageParam, signal }) =>
				fetchMarketProductsPage({
					fetchParams: FOLLOW_FETCH_PARAMS,
					pageSize,
					pageToken: pageParam,
					signal,
				}),
			initialPageParam: FIRST_MARKET_PAGE,
			getNextPageParam: nextMarketProductsPage,
			staleTime: 30_000,
		});
	}, [
		accountId,
		activeRole,
		fetchParams,
		pageSize,
		previewMode,
		queryClient,
		status,
	]);

	React.useEffect(() => {
		if (currentTab === "follow") return;
		void prefetchFollowProducts().catch(() => undefined);
	}, [currentTab, prefetchFollowProducts]);

	const handleTabChange = React.useCallback(
		(key: StoryTabKey) => {
			if (previewMode) return;
			if (key === currentTab) return;
			if (key === "follow") {
				void prefetchFollowProducts()
					.catch(() => undefined)
					.then(() => setTab("follow"));
				return;
			}
			void setTab(key === "recommend" ? null : key);
		},
		[currentTab, prefetchFollowProducts, previewMode, setTab],
	);

	return (
		<>
			{stories.length > 0 ? (
				<div
					inert={previewMode || undefined}
					className={
						previewMode ? "pointer-events-none select-none" : undefined
					}
				>
					<FeedStories
						items={stories}
						activeTab={currentTab}
						onTabChange={handleTabChange}
						previewMode={previewMode}
						hideTabsOnMobile
					/>
				</div>
			) : null}

			<div
				className={
					isFollowTab
						? "grid grid-cols-1 gap-6 items-start"
						: "grid grid-cols-1 gap-6 items-start min-[960px]:grid-cols-[260px_minmax(0,1fr)]"
				}
			>
				<aside
					className={
						isFollowTab
							? "market-list-sidebar min-[960px]:hidden"
							: "market-list-sidebar"
					}
					aria-label="篩選與分類"
					inert={previewMode || undefined}
					style={
						previewMode
							? { pointerEvents: "none", userSelect: "none" }
							: undefined
					}
				>
					<input
						type="checkbox"
						id="market-filter-toggle"
						className="market-list-sidebar__check"
						aria-label="展開篩選與分類"
					/>
					<label
						htmlFor="market-filter-toggle"
						className="market-list-sidebar__toggle"
					>
						<span>篩選與分類</span>
					</label>
					<div className="market-list-sidebar__body">
						<div className="market-list-sidebar__mobile-controls">
							<section className="market-list-sidebar__mobile-group">
								<h2>推薦商家</h2>
								<div
									className="market-list-sidebar__mobile-options market-list-sidebar__mobile-options--tabs"
									role="tablist"
									aria-label="推薦商家篩選"
								>
									{FEED_TABS.map((tab) => (
										<button
											key={tab.key}
											type="button"
											role="tab"
											aria-selected={tab.key === currentTab}
											data-active={tab.key === currentTab}
											onClick={() => handleTabChange(tab.key as StoryTabKey)}
										>
											{tab.label}
										</button>
									))}
								</div>
							</section>
							{isFollowTab ? null : (
								<section className="market-list-sidebar__mobile-group">
									<h2>商品排序</h2>
									<nav
										className="market-list-sidebar__mobile-options market-list-sidebar__mobile-options--sort"
										aria-label="商品排序"
									>
										{sortLinks.map((option) => (
											<Link
												key={option.value}
												href={option.href}
												scroll={false}
												data-active={option.value === currentSort}
												aria-current={
													option.value === currentSort ? "page" : undefined
												}
											>
												{option.label}
											</Link>
										))}
									</nav>
								</section>
							)}
						</div>
						{isFollowTab ? null : sidebar}
					</div>
				</aside>
				<div className="market-list-main flex flex-col gap-4 min-w-0">
					{productGrid}
				</div>
			</div>
		</>
	);
}
