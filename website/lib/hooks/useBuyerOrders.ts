"use client";

import {
	type BuyerOrder,
	type BuyerOrderListItem,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { orderingAppClient } from "@/lib/connect/ordering";
import { isResultUnknown } from "@/lib/connect/result-unknown";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export const BUYER_ORDERS_PAGE_SIZE = 20;

const NO_STATUSES: readonly OrderStatus[] = [];

export function useBuyerOrderList(
	statuses: readonly OrderStatus[] = NO_STATUSES,
	pageSize: number = BUYER_ORDERS_PAGE_SIZE,
) {
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useInfiniteQuery({
		queryKey: queryKeys.buyer.orderingList(identity, statuses, pageSize),
		queryFn: accountQueryFn(
			authStatus,
			({ pageParam, signal }: { pageParam: string; signal: AbortSignal }) =>
				orderingAppClient().listOrders(
					{
						statuses: [...statuses],
						pageSize,
						pageToken: pageParam,
					},
					{ signal },
				),
		),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
	});
	const pages = query.data?.pages;
	const orders = useMemo(
		(): BuyerOrderListItem[] =>
			authStatus === "signedIn"
				? (pages?.flatMap((page) => page.orders) ?? [])
				: [],
		[authStatus, pages],
	);
	return {
		orders,
		loading: accountQueryPending(authStatus, query.isLoading),
		loadingMore: query.isFetchingNextPage,
		error: query.error,
		hasMore: Boolean(query.hasNextPage),
		loadMore: async () => {
			if (!query.isFetchingNextPage && query.hasNextPage) {
				await query.fetchNextPage();
			}
		},
		retry: async () => {
			if (query.isFetchNextPageError) await query.fetchNextPage();
			else await query.refetch();
		},
	};
}

export function useBuyerOrderCounts() {
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useQuery({
		queryKey: queryKeys.buyer.orderingCounts(identity),
		queryFn: accountQueryFn(
			authStatus,
			async ({ signal }: { signal: AbortSignal }) => {
				const res = await orderingAppClient().getOrderStatusCounts(
					{},
					{ signal },
				);
				return {
					[OrderStatus.PENDING_PAYMENT]: Number(res.pendingPayment),
					[OrderStatus.PAID]: Number(res.paid),
					[OrderStatus.SHIPPED]: Number(res.shipped),
					[OrderStatus.COMPLETED]: Number(res.completed),
					[OrderStatus.CANCELLED]: Number(res.cancelled),
				} as Partial<Record<OrderStatus, number>>;
			},
		),
	});
	return authStatus === "signedIn" ? query.data : undefined;
}

export function useBuyerOrder(orderNo: string | undefined) {
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useQuery({
		queryKey: queryKeys.buyer.orderingOrder(identity, orderNo ?? ""),
		queryFn: accountQueryFn(
			authStatus,
			async ({ signal }: { signal: AbortSignal }): Promise<BuyerOrder> => {
				const res = await orderingAppClient().getOrder(
					{ orderNo: orderNo ?? "" },
					{ signal },
				);
				if (!res.order) throw new Error("GetOrder returned no order");
				return res.order;
			},
		),
		enabled: Boolean(orderNo),
	});
	return {
		order: authStatus === "signedIn" ? query.data : undefined,
		loading: accountQueryPending(authStatus, query.isLoading),
		error: query.error,
		retry: async () => {
			await query.refetch();
		},
	};
}

export function useRefreshBuyerOrders() {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	return () =>
		queryClient.invalidateQueries({
			queryKey: queryKeys.buyer.orderingAll(identity),
		});
}

export function useCancelOrder() {
	const refresh = useRefreshBuyerOrders();
	return useMutation({
		mutationKey: ["ordering", "cancel-order"],
		mutationFn: (orderNo: string) =>
			orderingAppClient().cancelOrder({ orderNo }),
		onSuccess: () => refresh(),
		onError: (error) => (isResultUnknown(error) ? undefined : refresh()),
	});
}

export function useConfirmReceipt() {
	const refresh = useRefreshBuyerOrders();
	return useMutation({
		mutationKey: ["ordering", "confirm-receipt"],
		mutationFn: (orderNo: string) =>
			orderingAppClient().confirmReceipt({ orderNo }),
		onSuccess: () => refresh(),
	});
}
