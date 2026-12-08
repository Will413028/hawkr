"use client";

import {
	type InfiniteData,
	useInfiniteQuery,
	useQueryClient,
} from "@tanstack/react-query";
import * as React from "react";
import { useListFreshnessScope } from "@/lib/hooks/useListFreshnessScope";
import { useMainTabActivationRefresh } from "@/lib/hooks/useMainTabActivationRefresh";
import { fetchMarketTokenPage } from "@/lib/market/fetchMarketPage";
import {
	type MarketHeadPage,
	marketHeadRequiresReplacement,
	mergeMarketHeadPages,
	preserveMarketBuyerState,
} from "@/lib/market/headRefresh";
import type { MarketFetchParams } from "@/lib/market/listFilters";
import type { MarketListSnapshot } from "@/lib/market/listSnapshot";
import type { MarketProductItem } from "@/lib/market/types";
import {
	MAIN_TAB_FULL_RECONCILE_MS,
	MAIN_TAB_STALE_MS,
} from "@/lib/navigation/main-tab-freshness";
import { queryKeys } from "@/lib/query/keys";
import { readMainTabRuntime } from "@/lib/state/main-tab-freshness-store";
import { useQueryIdentity } from "./useQueryIdentity";

export type MarketProductsPage = MarketHeadPage & { nextPageToken: string };
export interface MarketPageParam {
	token: string;
	page: number;
}
type MarketQueryData = InfiniteData<MarketProductsPage, MarketPageParam>;

interface PendingMarketRefresh {
	data: MarketQueryData;
	newCount: number;
	generation: string;
	queryToken: object;
}

interface UseMarketProductsOptions {
	initialProducts: MarketProductItem[];
	initialDone: boolean;
	initialNextPageToken?: string;
	pageSize: number;
	fetchParams: MarketFetchParams;
	restoredSnapshot?: MarketListSnapshot | null;
	enableActivationRefresh?: boolean;

	enableScopedActivationRefresh?: boolean;

	seedInitialData?: boolean;
}

function dedupeProducts(pages: MarketProductsPage[]) {
	const seen = new Set<string>();
	const products: MarketProductItem[] = [];
	for (const page of pages) {
		for (const product of page.products) {
			if (seen.has(product.id)) continue;
			seen.add(product.id);
			products.push(product);
		}
	}
	return products;
}

function supersededRefreshError() {
	return new DOMException("tab query changed", "AbortError");
}

export function marketProductsListQueryKey(
	fetchParams: MarketFetchParams,
	pageSize: number,
	accountId: string | null,
) {
	const viewerScope = fetchParams.followedStores
		? { viewerId: accountId ?? "anon" }
		: {};
	return queryKeys.products.list({
		...fetchParams,
		...viewerScope,
		pageSize,
	});
}

export async function fetchMarketProductsPage({
	fetchParams,
	pageSize,
	pageToken,
	page,
	signal,
}: {
	fetchParams: MarketFetchParams;
	pageSize: number;
	pageToken: string;
	page: number;
	signal?: AbortSignal;
}): Promise<MarketProductsPage> {
	const result = await fetchMarketTokenPage({
		fetchParams,
		pageSize,
		pageToken,
		signal,
	});
	return {
		products: result.products,
		page,
		hasMore: result.nextPageToken !== "",
		nextPageToken: result.nextPageToken,
	};
}

export const FIRST_MARKET_PAGE: MarketPageParam = { token: "", page: 1 };

export function nextMarketProductsPage(
	lastPage: MarketProductsPage,
): MarketPageParam | undefined {
	return lastPage.nextPageToken
		? { token: lastPage.nextPageToken, page: lastPage.page + 1 }
		: undefined;
}

export function useMarketProducts({
	initialProducts,
	initialDone,
	initialNextPageToken = "",
	pageSize,
	fetchParams,
	restoredSnapshot,
	enableActivationRefresh = false,
	enableScopedActivationRefresh = false,
	seedInitialData = true,
}: UseMarketProductsOptions) {
	const { accountId } = useQueryIdentity();
	const queryClient = useQueryClient();
	const queryKey = React.useMemo(
		() => marketProductsListQueryKey(fetchParams, pageSize, accountId),
		[fetchParams, pageSize, accountId],
	);
	const queryGeneration = React.useMemo(
		() => JSON.stringify(queryKey),
		[queryKey],
	);
	const restoreOriginRef = React.useRef({
		generation: queryGeneration,
		cacheUpdatedAt: queryClient.getQueryState(queryKey)?.dataUpdatedAt ?? 0,
		superseded: false,
	});
	const currentQueryState = queryClient.getQueryState(queryKey);
	const hasNewerCache =
		restoredSnapshot !== null &&
		restoredSnapshot !== undefined &&
		(restoreOriginRef.current.cacheUpdatedAt >
			(restoredSnapshot.savedAt ?? 0) ||
			((currentQueryState?.dataUpdateCount ?? 0) > 0 &&
				(currentQueryState?.dataUpdatedAt ?? 0) >
					(restoredSnapshot.savedAt ?? 0)));
	if (
		hasNewerCache ||
		restoreOriginRef.current.generation !== queryGeneration
	) {
		restoreOriginRef.current.superseded = true;
	}
	const restored = restoreOriginRef.current.superseded
		? null
		: (restoredSnapshot ?? null);
	const hasSeed = restored !== null || seedInitialData;
	const seedProducts = restored?.products ?? initialProducts;
	const seedPage = restored
		? restored.page
		: initialProducts.length === 0
			? 0
			: 1;
	const seedDone = restored?.done ?? initialDone;
	const queryGenerationRef = React.useRef(queryGeneration);
	queryGenerationRef.current = queryGeneration;
	const freshnessScope = useListFreshnessScope(queryKey);
	const seedTimestampRef = React.useRef({
		generation: queryGeneration,
		updatedAt: restored?.savedAt ?? Date.now(),
	});
	if (seedTimestampRef.current.generation !== queryGeneration) {
		seedTimestampRef.current = {
			generation: queryGeneration,
			updatedAt: restored?.savedAt ?? Date.now(),
		};
	}
	const initialDataUpdatedAt =
		restored?.savedAt ?? seedTimestampRef.current.updatedAt;
	const [snapshotResolutionReady, setSnapshotResolutionReady] =
		React.useState(false);
	React.useLayoutEffect(() => setSnapshotResolutionReady(true), []);
	const fetchPage = React.useCallback(
		(pageToken: string, page: number, signal?: AbortSignal) =>
			fetchMarketProductsPage({
				fetchParams,
				pageSize,
				pageToken,
				page,
				signal,
			}),
		[fetchParams, pageSize],
	);
	const seedNextPageToken = restored
		? ""
		: seedDone
			? ""
			: initialNextPageToken;
	const query = useInfiniteQuery({
		queryKey,
		queryFn: ({ pageParam, signal }) =>
			fetchPage(pageParam.token, pageParam.page, signal),
		initialPageParam: FIRST_MARKET_PAGE,
		initialData: hasSeed
			? {
					pages: [
						{
							products: seedProducts,
							page: seedPage,
							hasMore: seedNextPageToken !== "",
							nextPageToken: seedNextPageToken,
						},
					],
					pageParams: [{ token: "", page: seedPage }],
				}
			: undefined,
		initialDataUpdatedAt: hasSeed ? initialDataUpdatedAt : undefined,
		getNextPageParam: nextMarketProductsPage,
		staleTime: Number.POSITIVE_INFINITY,
		gcTime: 30 * 60 * 1000,
		refetchOnMount: false,
	});

	const restoredData = React.useMemo(
		() =>
			restored
				? {
						pages: [
							{
								products: restored.products,
								page: restored.page,
								hasMore: false,
								nextPageToken: "",
							},
						],
						pageParams: [{ token: "", page: restored.page }],
					}
				: null,
		[restored],
	);
	const appliedRestoredRef = React.useRef<MarketListSnapshot | null>(null);
	const restorePending =
		restoredData !== null && appliedRestoredRef.current !== restored;
	React.useLayoutEffect(() => {
		if (!restored || !restoredData || appliedRestoredRef.current === restored) {
			return;
		}
		appliedRestoredRef.current = restored;
		queryClient.setQueryData(queryKey, restoredData, {
			updatedAt: restored.savedAt ?? Date.now(),
		});
	}, [queryClient, queryKey, restored, restoredData]);

	const listWorkQueueRef = React.useRef<Promise<void>>(Promise.resolve());
	const enqueueListWork = React.useCallback(
		(work: () => Promise<void>): Promise<void> => {
			const run = listWorkQueueRef.current.catch(() => undefined).then(work);
			listWorkQueueRef.current = run.catch(() => undefined);
			return run;
		},
		[],
	);
	const [pendingRefresh, setPendingRefresh] =
		React.useState<PendingMarketRefresh | null>(null);
	const pendingRefreshRef = React.useRef<PendingMarketRefresh | null>(null);
	const commitPendingRefresh = React.useCallback(
		(next: PendingMarketRefresh | null) => {
			pendingRefreshRef.current = next;
			setPendingRefresh(next);
		},
		[],
	);
	const activePendingRefresh =
		pendingRefresh?.generation === queryGeneration ? pendingRefresh : null;
	React.useEffect(() => {
		if (
			pendingRefreshRef.current &&
			pendingRefreshRef.current.generation !== queryGeneration
		) {
			commitPendingRefresh(null);
		}
	}, [commitPendingRefresh, queryGeneration]);
	const refreshHead = React.useCallback(
		(signal: AbortSignal, onlyIfStale = false) => {
			const expectedGeneration = queryGeneration;
			return enqueueListWork(async () => {
				const queryToken = queryClient
					.getQueryCache()
					.find({ queryKey, exact: true });
				if (
					!queryToken ||
					signal.aborted ||
					queryGenerationRef.current !== expectedGeneration
				) {
					throw signal.reason ?? supersededRefreshError();
				}
				if (
					onlyIfStale &&
					Date.now() -
						(queryClient.getQueryState(queryKey)?.dataUpdatedAt ?? 0) <
						MAIN_TAB_STALE_MS.market
				) {
					return;
				}
				const freshPage = await fetchPage("", 1, signal);
				if (
					signal.aborted ||
					queryGenerationRef.current !== expectedGeneration ||
					queryClient.getQueryCache().find({ queryKey, exact: true }) !==
						queryToken
				) {
					throw supersededRefreshError();
				}
				const autoApply =
					!restored && typeof window !== "undefined" && window.scrollY <= 120;
				let requiresReplacement = false;
				let newCount = 0;
				let candidate: MarketQueryData = {
					pages: [freshPage],
					pageParams: [FIRST_MARKET_PAGE],
				};
				queryClient.setQueryData<MarketQueryData>(queryKey, (current) => {
					if (!current) return candidate;
					const freshPages = preserveMarketBuyerState(
						[freshPage],
						current.pages,
					);
					candidate = {
						pages: freshPages,
						pageParams: [FIRST_MARKET_PAGE],
					};
					const first = current.pages[0];
					requiresReplacement = marketHeadRequiresReplacement(
						first?.products ?? [],
						freshPages[0]?.products ?? [],
					);
					const existingIds = new Set(
						current.pages.flatMap((page) =>
							page.products.map((product) => product.id),
						),
					);
					newCount = freshPage.products.filter(
						(product) => !existingIds.has(product.id),
					).length;
					if (autoApply) return candidate;
					return {
						...current,
						pages: mergeMarketHeadPages(
							current.pages,
							freshPage.products,
							false,
						).pages,
					};
				});
				commitPendingRefresh(
					!autoApply && requiresReplacement
						? {
								data: candidate,
								newCount,
								generation: expectedGeneration,
								queryToken,
							}
						: null,
				);
			});
		},
		[
			commitPendingRefresh,
			enqueueListWork,
			fetchPage,
			queryClient,
			queryGeneration,
			queryKey,
			restored,
		],
	);
	const refreshAllPages = React.useCallback(
		(signal: AbortSignal) => {
			const expectedGeneration = queryGeneration;
			return enqueueListWork(async () => {
				const queryToken = queryClient
					.getQueryCache()
					.find({ queryKey, exact: true });
				if (
					!queryToken ||
					signal.aborted ||
					queryGenerationRef.current !== expectedGeneration
				) {
					throw signal.reason ?? supersededRefreshError();
				}
				const current = queryClient.getQueryData<MarketQueryData>(queryKey);
				if (!current || current.pages.length === 0) return;
				const rawFreshPages: MarketProductsPage[] = [];
				let cursor: MarketPageParam | undefined = FIRST_MARKET_PAGE;
				const targetCount = current.pages.reduce(
					(sum, page) => sum + page.products.length,
					0,
				);
				let fetchedCount = 0;
				while (
					cursor &&
					(rawFreshPages.length < current.pages.length ||
						fetchedCount < targetCount)
				) {
					if (
						signal.aborted ||
						queryGenerationRef.current !== expectedGeneration ||
						queryClient.getQueryCache().find({ queryKey, exact: true }) !==
							queryToken
					) {
						throw signal.reason ?? supersededRefreshError();
					}
					const fresh = await fetchPage(cursor.token, cursor.page, signal);
					rawFreshPages.push(fresh);
					fetchedCount += fresh.products.length;
					cursor = nextMarketProductsPage(fresh);
				}
				if (
					signal.aborted ||
					queryGenerationRef.current !== expectedGeneration ||
					queryClient.getQueryCache().find({ queryKey, exact: true }) !==
						queryToken
				) {
					throw supersededRefreshError();
				}
				const freshPages = preserveMarketBuyerState(
					rawFreshPages,
					current.pages,
				);
				const candidate: MarketQueryData = {
					pages: freshPages,
					pageParams: freshPages.map((page, index) =>
						index === 0
							? FIRST_MARKET_PAGE
							: {
									token: freshPages[index - 1]?.nextPageToken ?? "",
									page: page.page,
								},
					),
				};
				const requiresReplacement =
					current.pages.length !== freshPages.length ||
					current.pages.some((page, index) =>
						marketHeadRequiresReplacement(
							page.products,
							freshPages[index]?.products ?? [],
						),
					);
				const existingIds = new Set(
					current.pages.flatMap((page) =>
						page.products.map((product) => product.id),
					),
				);
				const newCount = freshPages
					.flatMap((page) => page.products)
					.filter((product) => !existingIds.has(product.id)).length;
				const autoApply =
					!restored && typeof window !== "undefined" && window.scrollY <= 120;
				if (autoApply) {
					queryClient.setQueryData(queryKey, candidate);
					commitPendingRefresh(null);
					return;
				}
				queryClient.setQueryData<MarketQueryData>(queryKey, {
					...current,
					pages: mergeMarketHeadPages(
						current.pages,
						freshPages.flatMap((page) => page.products),
						false,
					).pages,
				});
				commitPendingRefresh(
					requiresReplacement
						? {
								data: candidate,
								newCount,
								generation: expectedGeneration,
								queryToken,
							}
						: null,
				);
			});
		},
		[
			commitPendingRefresh,
			enqueueListWork,
			fetchPage,
			queryClient,
			queryGeneration,
			queryKey,
			restored,
		],
	);
	const activationEnabled =
		(enableActivationRefresh || enableScopedActivationRefresh) &&
		snapshotResolutionReady &&
		query.data !== undefined;
	const fullActivationRefresh = useMainTabActivationRefresh({
		scope: `${freshnessScope}:full`,
		freshAt:
			readMainTabRuntime(`${freshnessScope}:full`).lastSuccessAt ||
			query.dataUpdatedAt,
		staleMs: MAIN_TAB_FULL_RECONCILE_MS,
		enabled: activationEnabled,
		refresh: refreshAllPages,
	});
	const activationRefresh = useMainTabActivationRefresh({
		scope: freshnessScope,
		freshAt: restored?.savedAt ?? query.dataUpdatedAt,
		staleMs: MAIN_TAB_STALE_MS.market,
		enabled: activationEnabled,
		refresh: (signal) => refreshHead(signal, true),
	});
	const applyPendingFresh = React.useCallback(() => {
		if (!activePendingRefresh) return;
		void enqueueListWork(async () => {
			const latest = pendingRefreshRef.current;
			if (
				!latest ||
				latest.generation !== queryGeneration ||
				queryGenerationRef.current !== queryGeneration ||
				queryClient.getQueryCache().find({ queryKey, exact: true }) !==
					latest.queryToken
			) {
				return;
			}
			queryClient.setQueryData(queryKey, latest.data);
			commitPendingRefresh(null);
			window.scrollTo({ top: 0, behavior: "auto" });
		});
	}, [
		activePendingRefresh,
		commitPendingRefresh,
		enqueueListWork,
		queryClient,
		queryGeneration,
		queryKey,
	]);

	const queryPages = query.data?.pages;
	const pages = React.useMemo(
		() =>
			restorePending && restoredData ? restoredData.pages : (queryPages ?? []),
		[restorePending, restoredData, queryPages],
	);
	const products = React.useMemo(() => dedupeProducts(pages), [pages]);
	const lastPage = pages.at(-1);
	const page = lastPage?.page ?? seedPage;
	const refresh = React.useCallback(async () => {
		const controller = new AbortController();
		await refreshHead(controller.signal);
	}, [refreshHead]);
	const loadMore = React.useCallback(async () => {
		await enqueueListWork(async () => {
			if (!query.isFetchingNextPage && query.hasNextPage) {
				await query.fetchNextPage();
			}
		});
	}, [
		enqueueListWork,
		query.fetchNextPage,
		query.hasNextPage,
		query.isFetchingNextPage,
	]);

	return {
		products,
		page,
		done: !query.hasNextPage,
		loading: query.isFetchingNextPage,
		initialLoading: query.isPending,
		refreshing:
			activationRefresh.refreshing || fullActivationRefresh.refreshing,
		hasPendingFresh: activePendingRefresh !== null,
		pendingNewCount: activePendingRefresh?.newCount ?? 0,
		applyPendingFresh,
		refresh,
		loadMore,
	};
}
