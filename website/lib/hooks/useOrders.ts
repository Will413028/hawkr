"use client";

import {
	keepPreviousData,
	useInfiniteQuery,
	useQuery,
} from "@tanstack/react-query";
import { useMemo } from "react";
import { fetchMyAfterSales } from "@/lib/after-sales/buyer-repo";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import type { AuthStatus } from "@/lib/auth/session-state";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { AfterSaleCaseStatus } from "@/lib/codemeta/enums";
import {
	denormalizeStatus,
	fetchOrder,
	fetchOrderStatusCounts,
	fetchOrders,
} from "@/lib/orders/repo";
import type { Order } from "@/lib/orders/types";
import { queryKeys } from "@/lib/query/keys";
import {
	type SellerDataScope,
	useSellerDataScope,
} from "@/lib/seller-data/scope";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseOrderListResult {
	orders: Order[];
	loading: boolean;
	refreshing: boolean;
	loadingMore: boolean;
	error: string | null;
	page: number;
	pageSize: number;
	total: number;
	hasMore: boolean;
	refresh: () => Promise<void>;
	loadMore: () => Promise<void>;
}

interface OrderQueryOptions {
	buyerId?: string;

	view?: "seller";
}

interface OrderPageContext {
	pageParam: number;
	signal?: AbortSignal;
}

function ordersQueryFn<TFn extends (...args: never[]) => unknown>(
	seller: boolean,
	authStatus: AuthStatus,
	fn: TFn,
) {
	return seller ? fn : accountQueryFn(authStatus, fn);
}

function ordersLoading(
	seller: boolean,
	scope: SellerDataScope,
	authStatus: AuthStatus,
	queryIsLoading: boolean,
): boolean {
	return seller && scope.mode === "delegated"
		? queryIsLoading
		: accountQueryPending(authStatus, queryIsLoading);
}

export function useOrderList(
	status?: string,
	options: OrderQueryOptions = {},
): UseOrderListResult {
	const { buyerId, view } = options;
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const seller = view === "seller";
	const queryParams = { status, buyerId, view };
	const query = useInfiniteQuery({
		queryKey: seller
			? scope.keys.orders(queryParams)
			: queryKeys.buyer.orders(identity, queryParams),
		queryFn: ordersQueryFn(
			seller,
			authStatus,
			({ pageParam, signal }: OrderPageContext) =>
				seller
					? scope.repos.orders.fetchOrders({
							status,
							page: pageParam,
							pageSize: 20,
							buyerId,
							view,
							signal,
						})
					: fetchOrders({
							status,
							page: pageParam,
							pageSize: 20,
							buyerId,
							view,
							signal,
						}),
		),
		initialPageParam: 1,
		enabled: seller
			? scope.canRead("orders", identity.activeRole !== null)
			: undefined,
		placeholderData: keepPreviousData,
		getNextPageParam: (lastPage) => {
			const loaded = lastPage.page * lastPage.pageSize;
			return loaded < lastPage.total ? lastPage.page + 1 : undefined;
		},
	});
	const pages = query.data?.pages;
	const orders = useMemo(
		() => pages?.flatMap((page) => page.records) ?? [],
		[pages],
	);
	const noOrders = useMemo((): Order[] => [], []);
	const lastPage = pages?.at(-1);
	const page = lastPage?.page ?? 1;
	const pageSize = lastPage?.pageSize ?? 20;
	const total = lastPage?.total ?? 0;
	const error = query.error instanceof Error ? query.error.message : null;

	return {
		orders: authStatus === "signedIn" || seller ? orders : noOrders,
		loading: ordersLoading(seller, scope, authStatus, query.isLoading),
		refreshing: query.isFetching && !query.isFetchingNextPage,
		loadingMore: query.isFetchingNextPage,
		error,
		page,
		pageSize,
		total,
		hasMore: Boolean(query.hasNextPage),
		refresh: async () => {
			await query.refetch();
		},
		loadMore: async () => {
			if (!query.isFetchingNextPage && query.hasNextPage) {
				await query.fetchNextPage();
			}
		},
	};
}

interface UseAllOrdersResult {
	orders: Order[];
	loading: boolean;
	refreshing: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

export function useAllSellerOrders(
	options: { view?: "seller"; enabled?: boolean } = {},
): UseAllOrdersResult {
	const { view, enabled: enabledOverride } = options;
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const seller = view === "seller";
	const enabled =
		(seller ? scope.canRead("orders", identity.activeRole !== null) : true) &&
		(enabledOverride ?? true);
	const query = useQuery({
		queryKey: seller
			? scope.keys.orders({ view, scope: "all" })
			: queryKeys.buyer.orders(identity, { type: "all", view }),
		queryFn: ordersQueryFn(
			seller,
			authStatus,
			async ({ signal }: { signal?: AbortSignal }) => {
				const pageSize = 100;
				const all: Order[] = [];
				let page = 1;
				for (let guard = 0; guard < 100; guard += 1) {
					const res = seller
						? await scope.repos.orders.fetchOrders({
								page,
								pageSize,
								view,
								signal,
							})
						: await fetchOrders({ page, pageSize, view, signal });
					all.push(...res.records);
					const loaded = res.page * res.pageSize;
					if (res.records.length === 0 || loaded >= res.total) break;
					page += 1;
				}
				return all;
			},
		),
		enabled,
	});

	const orders = useMemo(
		() =>
			(enabled && (seller || authStatus === "signedIn") && query.data) || [],
		[enabled, seller, authStatus, query.data],
	);

	return {
		orders,
		loading: ordersLoading(seller, scope, authStatus, query.isLoading),
		refreshing: query.isFetching,
		error: query.error instanceof Error ? query.error.message : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}

const AFTER_SALE_KEY = "after_sale";

const AFTER_SALE_IN_PROGRESS_CSV = [
	AfterSaleCaseStatus.PENDING,
	AfterSaleCaseStatus.RETURN_PENDING,
	AfterSaleCaseStatus.RETURN_SHIPPING,
	AfterSaleCaseStatus.RETURN_AT_STORE,
	AfterSaleCaseStatus.RETURN_DELIVERED,
	AfterSaleCaseStatus.RETURN_FAILED,
	AfterSaleCaseStatus.RETURN_RECEIVED,
	AfterSaleCaseStatus.REFUND_PROCESSING,
].join(",");

export interface UseOrderStatusCountsResult {
	counts: Record<string, number>;
	error: string | null;
	loading: boolean;
	refresh: () => Promise<void>;
}

export function useOrderStatusCounts(
	statusCsvList: ReadonlyArray<string>,
	options: OrderQueryOptions = {},
): UseOrderStatusCountsResult {
	const { buyerId, view } = options;
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const enabled =
		view === "seller"
			? scope.mode === "seller" && identity.activeRole !== null
			: true;

	const query = useQuery({
		queryKey:
			view === "seller"
				? scope.keys.orderCounts({
						statusCsvList,
						buyerId,
						view,
					})
				: queryKeys.buyer.orders(identity, {
						type: "counts",
						statusCsvList,
						buyerId,
					}),
		queryFn: ordersQueryFn(
			view === "seller",
			authStatus,
			async ({ signal }: { signal?: AbortSignal }) => {
				const needsAfterSale = statusCsvList.some((csv) =>
					csv.split(",").some((token) => token.trim() === AFTER_SALE_KEY),
				);
				const [rollup, afterSaleTotal] = await Promise.all([
					fetchOrderStatusCounts({ signal }),
					needsAfterSale
						? fetchMyAfterSales({
								pageSize: 1,
								status: AFTER_SALE_IN_PROGRESS_CSV,
							})
								.then((r) => r.total)
								.catch(() => 0)
						: Promise.resolve(0),
				]);
				const entries = statusCsvList.map((csv) => {
					if (!csv) return [csv, rollup.total] as const;

					if (csv.split(",").some((token) => token.trim() === AFTER_SALE_KEY)) {
						return [csv, afterSaleTotal] as const;
					}
					const sum = denormalizeStatus(csv)
						.split(",")
						.reduce(
							(acc, code) => acc + (rollup.countsByStatus[code.trim()] ?? 0),
							0,
						);
					return [csv, sum] as const;
				});
				return Object.fromEntries(entries);
			},
		),
		enabled,
	});

	const counts = useMemo(
		() =>
			(enabled &&
				(view === "seller" || authStatus === "signedIn") &&
				query.data) ||
			{},
		[enabled, view, authStatus, query.data],
	);

	return {
		counts,
		error: query.error instanceof Error ? query.error.message : null,
		loading: ordersLoading(
			view === "seller",
			scope,
			authStatus,
			query.isLoading,
		),
		refresh: async () => {
			await query.refetch();
		},
	};
}

interface UseOrderResult {
	order: Order | null;
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

export function useOrder(
	orderNo: string | undefined,
	opts?: { view?: "seller" },
): UseOrderResult {
	const view = opts?.view;
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const seller = view === "seller";
	const query = useQuery({
		queryKey: seller
			? scope.keys.order(orderNo ?? "", { view })
			: queryKeys.buyer.order(identity, orderNo ?? ""),
		queryFn: ordersQueryFn(seller, authStatus, () =>
			seller
				? scope.repos.orders.fetchOrder(orderNo ?? "", { view: "seller" })
				: fetchOrder(orderNo ?? ""),
		),
		enabled:
			Boolean(orderNo) &&
			(seller ? scope.canRead("orders", identity.activeRole !== null) : true),
	});

	return {
		order: query.data ?? null,
		loading: ordersLoading(seller, scope, authStatus, query.isLoading),
		error: query.error instanceof Error ? query.error.message : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}
