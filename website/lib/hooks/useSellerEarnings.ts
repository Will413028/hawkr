"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { queryKeys } from "@/lib/query/keys";
import {
	createPayoutView,
	fetchEarningsBalances,
	fetchEarningsEntries,
	fetchEarningsSummary,
	fetchPayoutStores,
	fetchPayoutTransfers,
} from "@/lib/seller/earnings";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { useQueryIdentity } from "./useQueryIdentity";

function useEarningsAccess() {
	const status = useAccountStatus();
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	return {
		status,
		identity,
		enabled: scope.hasCapability("account.profile"),
	};
}

export function usePayoutStores() {
	const { status, identity, enabled } = useEarningsAccess();
	const query = useQuery({
		queryKey: queryKeys.seller.payoutStores(identity),
		queryFn: accountQueryFn(status, () => fetchPayoutStores()),
		enabled,
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		stores: query.data ?? null,
		loading: accountQueryPending(status, query.isLoading),
		error: query.data === undefined ? query.error : null,
		refetch: query.refetch,
	};
}

export function useEarningsBalances(storeId: string) {
	const { status, identity, enabled } = useEarningsAccess();
	const query = useQuery({
		queryKey: queryKeys.seller.earnings(identity, {
			view: "balances",
			storeId,
		}),
		queryFn: accountQueryFn(status, () => fetchEarningsBalances(storeId)),
		enabled,
		staleTime: 30_000,
	});
	return {
		data: query.data ?? null,
		loading: accountQueryPending(status, query.isLoading),
		error: query.data === undefined ? query.error : null,
		refetch: query.refetch,
	};
}

export function useEarningsSummary(
	storeId: string,
	year: number,
	month: number,
) {
	const { status, identity, enabled } = useEarningsAccess();
	const query = useQuery({
		queryKey: queryKeys.seller.earnings(identity, {
			view: "summary",
			storeId,
			year,
			month,
		}),
		queryFn: accountQueryFn(status, () =>
			fetchEarningsSummary(storeId, year, month),
		),
		enabled,
		staleTime: 30_000,
	});
	return {
		data: query.data ?? null,
		loading: accountQueryPending(status, query.isLoading),
		error: query.data === undefined ? query.error : null,
		refetch: query.refetch,
	};
}

export function useEarningsEntries(storeId: string) {
	const { status, identity, enabled } = useEarningsAccess();
	const query = useInfiniteQuery({
		queryKey: queryKeys.seller.earnings(identity, {
			view: "entries",
			storeId,
		}),
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			fetchEarningsEntries(storeId, pageParam),
		),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		enabled,
		staleTime: 30_000,
	});
	return {
		items: query.data?.pages.flatMap((page) => page.entries) ?? null,
		loading: accountQueryPending(status, query.isLoading),
		error: query.data === undefined ? query.error : null,
		moreFailed: query.isFetchNextPageError,
		hasMore: query.hasNextPage,
		loadingMore: query.isFetchingNextPage,
		loadMore: () => query.fetchNextPage(),
		refetch: query.refetch,
	};
}

export function usePayoutTransfers(storeId: string) {
	const { status, identity, enabled } = useEarningsAccess();
	const query = useInfiniteQuery({
		queryKey: queryKeys.seller.earnings(identity, {
			view: "transfers",
			storeId,
		}),
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			fetchPayoutTransfers(storeId, pageParam),
		),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		enabled,
		staleTime: 30_000,
	});
	return {
		items: query.data?.pages.flatMap((page) => page.transfers) ?? null,
		loading: accountQueryPending(status, query.isLoading),
		error: query.data === undefined ? query.error : null,
		moreFailed: query.isFetchNextPageError,
		hasMore: query.hasNextPage,
		loadingMore: query.isFetchingNextPage,
		loadMore: () => query.fetchNextPage(),
		refetch: query.refetch,
	};
}

export function usePayoutView(storeId: string) {
	const { status, identity, enabled } = useEarningsAccess();
	const query = useQuery({
		queryKey: queryKeys.seller.earnings(identity, {
			view: "payout-session",
			storeId,
		}),
		queryFn: accountQueryFn(status, () => createPayoutView(storeId)),
		enabled,
		gcTime: 0,
		staleTime: (current) =>
			current.state.data?.kind === "unavailable" ? 0 : Number.POSITIVE_INFINITY,
		retry: false,
		refetchOnWindowFocus: (current) =>
			current.state.data?.kind === "unavailable",
		refetchOnReconnect: (current) => current.state.data?.kind === "unavailable",
	});
	return {
		view: query.data ?? null,
		error: query.data === undefined ? query.error : null,
		refetch: query.refetch,
	};
}
