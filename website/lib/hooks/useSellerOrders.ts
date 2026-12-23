"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import {
	type Carrier,
	OrderStatus,
	type SellerOrder,
	type SellerOrderListItem,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	useInfiniteQuery,
	useMutation,
	useQueries,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { useMemo } from "react";
import { useAuth } from "@/lib/auth/context";
import { orderingAppClient } from "@/lib/connect/ordering";
import { isResultUnknown } from "@/lib/connect/result-unknown";
import { sellerAppClient } from "@/lib/connect/seller";
import { queryKeys } from "@/lib/query/keys";
import { hasCapability } from "@/lib/seller/store";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { useQueryIdentity } from "./useQueryIdentity";
import { useSellerSelf } from "./useSellerSelf";

export const SELLER_ORDERS_PAGE_SIZE = 20;
const EXPORT_PAGE_SIZE = 50;

const NO_STATUSES: readonly OrderStatus[] = [];
const NO_ORDERS: SellerOrderListItem[] = [];

export interface SellerOrderFilter {
	statuses?: readonly OrderStatus[];
	keyword?: string;
	buyerId?: string;
}

function useCanReadOrders(): boolean {
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	return scope.canRead("orders", identity.activeRole !== null);
}

function filterRequest(filter: SellerOrderFilter) {
	return {
		statuses: [...(filter.statuses ?? NO_STATUSES)],
		keyword: filter.keyword ?? "",
		buyerId: filter.buyerId ?? "",
	};
}

export function useSellerOrderList(
	filter: SellerOrderFilter = {},
	options: { pageSize?: number; enabled?: boolean } = {},
) {
	const scope = useSellerDataScope();
	const canRead = useCanReadOrders();
	const enabled = canRead && (options.enabled ?? true);
	const pageSize = options.pageSize ?? SELLER_ORDERS_PAGE_SIZE;
	const request = filterRequest(filter);
	const query = useInfiniteQuery({
		queryKey: scope.keys.orders({ view: "list", pageSize, ...request }),
		queryFn: ({
			pageParam,
			signal,
		}: {
			pageParam: string;
			signal: AbortSignal;
		}) =>
			orderingAppClient(scope.transport).listSellerOrders(
				{ ...request, pageSize, pageToken: pageParam },
				{ signal },
			),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		enabled,
		gcTime: 0,
	});
	const pages = query.data?.pages;
	const orders = useMemo(
		(): SellerOrderListItem[] =>
			pages?.flatMap((page) => page.orders) ?? NO_ORDERS,
		[pages],
	);
	return {
		orders: enabled ? orders : NO_ORDERS,
		loading: query.isLoading,
		refreshing: query.isFetching && !query.isFetchingNextPage,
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
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useFetchAllSellerOrders() {
	const scope = useSellerDataScope();
	return async (filter: SellerOrderFilter): Promise<SellerOrderListItem[]> => {
		const client = orderingAppClient(scope.transport);
		const request = filterRequest(filter);
		const all: SellerOrderListItem[] = [];
		let pageToken = "";
		do {
			const page = await client.listSellerOrders({
				...request,
				pageSize: EXPORT_PAGE_SIZE,
				pageToken,
			});
			all.push(...page.orders);
			pageToken = page.nextPageToken;
		} while (pageToken);
		return all;
	};
}

export function useLatestSellerOrders(buyerIds: readonly string[]) {
	const scope = useSellerDataScope();
	const enabled = useCanReadOrders();
	return useQueries({
		queries: buyerIds.map((buyerId) => ({
			queryKey: scope.keys.orders({ view: "latest", buyerId }),
			queryFn: async ({ signal }: { signal: AbortSignal }) => {
				const res = await orderingAppClient(scope.transport).listSellerOrders(
					{ buyerId, pageSize: 1 },
					{ signal },
				);
				return res.orders[0] ?? null;
			},
			enabled,
			staleTime: 30_000,
		})),
		combine: (results) => {
			const latest = new Map<string, SellerOrderListItem>();
			results.forEach((result, index) => {
				if (result.data) latest.set(buyerIds[index], result.data);
			});
			return {
				latest,
				loading: results.some((result) => result.isLoading),
			};
		},
	});
}

export interface SellerOrderCounts {
	pending: number;
	in_transit: number;
	completed: number;
}

export function useSellerOrderCounts() {
	const scope = useSellerDataScope();
	const enabled = useCanReadOrders();
	const query = useQuery({
		queryKey: scope.keys.orderCounts({}),
		queryFn: async ({ signal }): Promise<SellerOrderCounts> => {
			const res = await orderingAppClient(
				scope.transport,
			).getSellerOrderStatusCounts({}, { signal });
			return {
				pending: Number(res.pendingShipment),
				in_transit: Number(res.inProgress),
				completed: Number(res.closed),
			};
		},
		enabled,
	});
	return {
		counts: query.data,
		error: query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useSellerOrder(orderNo: string) {
	const scope = useSellerDataScope();
	const canRead = useCanReadOrders();
	const query = useQuery({
		queryKey: scope.keys.order(orderNo, { view: "detail" }),
		queryFn: async ({ signal }): Promise<SellerOrder> => {
			const res = await orderingAppClient(scope.transport).getSellerOrder(
				{ orderNo },
				{ signal },
			);
			if (!res.order) throw new Error("GetSellerOrder returned no order");
			return res.order;
		},
		enabled: canRead && Boolean(orderNo),
	});
	return {
		order: query.data,
		loading: query.isLoading,
		notFound:
			query.error !== null &&
			ConnectError.from(query.error).code === Code.NotFound,
		error: query.error,
		retry: async () => {
			await query.refetch();
		},
	};
}

export function useSellerOrderEarnings(
	orderNo: string,
	orderStatus: OrderStatus,
) {
	const scope = useSellerDataScope();
	const enabled =
		scope.hasCapability("orders.earnings") &&
		orderStatus !== OrderStatus.PENDING_PAYMENT;
	const query = useQuery({
		queryKey: scope.keys.order(orderNo, { view: "earnings", orderStatus }),
		queryFn: async ({ signal }) => {
			try {
				return await sellerAppClient(scope.transport).getMyOrderEarnings(
					{ orderNo },
					{ signal },
				);
			} catch (err) {
				if (ConnectError.from(err).code === Code.NotFound) return null;
				throw err;
			}
		},
		enabled,
	});
	return {
		earnings: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		retry: async () => {
			await query.refetch();
		},
	};
}

export function useShipCapability() {
	const scope = useSellerDataScope();
	const { data: self } = useSellerSelf();
	const auth = useAuth();
	return {
		canShip:
			scope.hasCapability("orders.fulfill") &&
			self !== null &&
			hasCapability(self, SellerCapability.ORDER_FULFILL),
		suspended: auth.status === "signedIn" && Boolean(auth.identity.suspension),
	};
}

export function useCancelCapability() {
	const scope = useSellerDataScope();
	const { data: self } = useSellerSelf();
	const auth = useAuth();
	return {
		canCancel:
			scope.hasCapability("orders.fulfill") &&
			self !== null &&
			hasCapability(self, SellerCapability.ORDER_CONTRACT),
		suspended: auth.status === "signedIn" && Boolean(auth.identity.suspension),
	};
}

export function useRefreshSellerOrders() {
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	return async () => {
		const family = (key: readonly unknown[]) => key.slice(0, -1);
		await Promise.all([
			queryClient.invalidateQueries({ queryKey: family(scope.keys.orders()) }),
			queryClient.invalidateQueries({
				queryKey: family(scope.keys.orderCounts()),
			}),
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.dashboard(identity),
			}),
		]);
	};
}

export interface ShipOrderInput {
	orderNo: string;
	carrier: Carrier;
	carrierName: string;
	trackingNo: string;
	requestId: string;
}

export function useShipOrder() {
	const scope = useSellerDataScope();
	const refresh = useRefreshSellerOrders();
	return useMutation({
		mutationKey: ["ordering", "ship-order"],
		mutationFn: (input: ShipOrderInput) =>
			orderingAppClient(scope.transport).shipOrder(input),
		onSettled: () => refresh(),
	});
}

export function useCancelSellerOrder() {
	const scope = useSellerDataScope();
	const refresh = useRefreshSellerOrders();
	return useMutation({
		mutationKey: ["ordering", "cancel-seller-order"],
		mutationFn: (input: { orderNo: string; remark: string }) =>
			orderingAppClient(scope.transport).cancelSellerOrder(input),
		onSuccess: () => refresh(),
		onError: (error) => (isResultUnknown(error) ? undefined : refresh()),
	});
}
