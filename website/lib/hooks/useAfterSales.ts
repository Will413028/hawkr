"use client";

import type { PostalAddress } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import type {
	AfterSale,
	BuyerAfterSaleListItem,
	Carrier,
	ReturnAddress,
	ReturnReason,
	ReturnShippingPayer,
	SellerAfterSaleListItem,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { MoneyValue } from "@hawkr/api/proto/money";
import {
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAuth } from "@/lib/auth/context";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { orderingAppClient } from "@/lib/connect/ordering";
import { isResultUnknown } from "@/lib/connect/result-unknown";
import { queryKeys } from "@/lib/query/keys";
import { hasCapability } from "@/lib/seller/store";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { useRefreshBuyerOrders } from "./useBuyerOrders";
import { useQueryIdentity } from "./useQueryIdentity";
import { useRefreshSellerOrders } from "./useSellerOrders";
import { useSellerSelf } from "./useSellerSelf";

const PAGE_SIZE = 20;

export function useBuyerAfterSaleList() {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useInfiniteQuery({
		queryKey: queryKeys.buyer.afterSales(identity, { pageSize: PAGE_SIZE }),
		queryFn: accountQueryFn(
			status,
			({ pageParam, signal }: { pageParam: string; signal: AbortSignal }) =>
				orderingAppClient().listAfterSales(
					{ pageSize: PAGE_SIZE, pageToken: pageParam },
					{ signal },
				),
		),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
	});
	const pages = query.data?.pages;
	const entries = useMemo(
		(): BuyerAfterSaleListItem[] =>
			status === "signedIn"
				? (pages?.flatMap((page) => page.afterSales) ?? [])
				: [],
		[status, pages],
	);
	return {
		entries,
		loading: accountQueryPending(status, query.isLoading),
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

export function useBuyerAfterSale(afterSaleId: string) {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useQuery({
		queryKey: queryKeys.buyer.afterSale(identity, afterSaleId),
		queryFn: accountQueryFn(
			status,
			async ({ signal }: { signal: AbortSignal }): Promise<AfterSale> => {
				const res = await orderingAppClient().getAfterSale(
					{ afterSaleId },
					{ signal },
				);
				if (!res.afterSale) throw new Error("GetAfterSale returned no entry");
				return res.afterSale;
			},
		),
		enabled: Boolean(afterSaleId),
	});
	return {
		afterSale: status === "signedIn" ? query.data : undefined,
		loading: accountQueryPending(status, query.isLoading),
		error: query.error,
		retry: async () => {
			await query.refetch();
		},
	};
}

export function useRefreshBuyerAfterSales() {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const refreshOrders = useRefreshBuyerOrders();
	return async () => {
		await Promise.all([
			refreshOrders(),
			queryClient.invalidateQueries({
				queryKey: queryKeys.buyer.afterSales(identity).slice(0, -1),
			}),
		]);
	};
}

function useBuyerWrite<Input, Output>(
	name: string,
	call: (input: Input) => Promise<Output>,
) {
	const refresh = useRefreshBuyerAfterSales();
	return useMutation({
		mutationKey: ["ordering", name],
		mutationFn: call,
		onSuccess: () => refresh(),
		onError: (error) => (isResultUnknown(error) ? undefined : refresh()),
	});
}

export function useCreateReturnRequest() {
	return useBuyerWrite(
		"create-return-request",
		(input: {
			orderNo: string;
			reason: ReturnReason;
			description: string;
			evidenceStagedTokens: string[];
			requestId: string;
		}) => orderingAppClient().createReturnRequest(input),
	);
}

export function useReportNotReceived() {
	return useBuyerWrite(
		"report-not-received",
		(input: { orderNo: string; description: string; requestId: string }) =>
			orderingAppClient().reportNotReceived(input),
	);
}

export function useWithdrawAfterSale() {
	return useBuyerWrite("withdraw-after-sale", (afterSaleId: string) =>
		orderingAppClient().withdrawAfterSale({ afterSaleId }),
	);
}

export function useShipReturn() {
	return useBuyerWrite(
		"ship-return",
		(input: {
			returnRequestId: string;
			carrier?: Carrier;
			carrierName?: string;
			trackingNo?: string;
		}) => orderingAppClient().shipReturn(input),
	);
}

export function useAfterSaleCapability() {
	const scope = useSellerDataScope();
	const auth = useAuth();
	const ownStore = scope.delegationSessionId === null;
	const { data: self } = useSellerSelf({ enabled: ownStore });
	return {
		canHandle:
			ownStore &&
			self !== null &&
			hasCapability(self, SellerCapability.ORDER_CONTRACT),
		suspended: auth.status === "signedIn" && Boolean(auth.identity.suspension),
		delegated: !ownStore,
	};
}

export function useSellerAfterSaleList(shown: boolean) {
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	const active =
		shown &&
		scope.delegationSessionId === null &&
		scope.canRead("orders", identity.activeRole !== null);
	const query = useInfiniteQuery({
		queryKey: queryKeys.seller.afterSales(identity, { openOnly: true }),
		queryFn: ({
			pageParam,
			signal,
		}: {
			pageParam: string;
			signal: AbortSignal;
		}) =>
			orderingAppClient(scope.transport).listSellerAfterSales(
				{ openOnly: true, pageSize: PAGE_SIZE, pageToken: pageParam },
				{ signal },
			),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		enabled: active,
		gcTime: 0,
	});
	const pages = query.data?.pages;
	const entries = useMemo(
		(): SellerAfterSaleListItem[] =>
			active ? (pages?.flatMap((page) => page.afterSales) ?? []) : [],
		[active, pages],
	);
	return {
		entries,
		loading: query.isLoading,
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
			if (active) await query.refetch();
		},
	};
}

export function useRefreshSellerAfterSales() {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const refreshOrders = useRefreshSellerOrders();
	return async () => {
		await Promise.all([
			refreshOrders(),
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.afterSales(identity).slice(0, -1),
			}),
		]);
	};
}

function useSellerWrite<Input, Output>(
	name: string,
	call: (
		client: ReturnType<typeof orderingAppClient>,
		input: Input,
	) => Promise<Output>,
) {
	const scope = useSellerDataScope();
	const refresh = useRefreshSellerAfterSales();
	return useMutation({
		mutationKey: ["ordering", name],
		mutationFn: (input: Input) =>
			call(orderingAppClient(scope.transport), input),
		onSuccess: () => refresh(),
		onError: (error) => (isResultUnknown(error) ? undefined : refresh()),
	});
}

export function useApproveReturnRequest() {
	return useSellerWrite(
		"approve-return-request",
		(
			client,
			input: {
				returnRequestId: string;
				returnAddress: {
					receiverName: ReturnAddress["receiverName"];
					receiverPhone: ReturnAddress["receiverPhone"];
					address: Pick<
						PostalAddress,
						"regionCode" | "administrativeArea" | "locality" | "addressLines"
					>;
				};
				shippingPayer: ReturnShippingPayer;
				returnLabel?: {
					stagedToken: string;
					carrier: Carrier;
					carrierName: string;
					trackingNo: string;
				};
			},
		) => client.approveReturnRequest(input),
	);
}

export function useRejectReturnRequest() {
	return useSellerWrite(
		"reject-return-request",
		(client, input: { returnRequestId: string; reason: string }) =>
			client.rejectReturnRequest(input),
	);
}

export function useRefundReturnWithoutShipping() {
	return useSellerWrite(
		"refund-return-without-shipping",
		(client, returnRequestId: string) =>
			client.refundReturnWithoutShipping({ returnRequestId }),
	);
}

export function useConfirmReturnReceipt() {
	return useSellerWrite(
		"confirm-return-receipt",
		(
			client,
			input: {
				returnRequestId: string;
				refundAmount: MoneyValue;
				shortRefundReason: string;
				evidenceStagedTokens: string[];
			},
		) => client.confirmReturnReceipt(input),
	);
}

export function useExtendReturnConfirmation() {
	return useSellerWrite(
		"extend-return-confirmation",
		(client, returnRequestId: string) =>
			client.extendReturnConfirmation({ returnRequestId }),
	);
}

export function useApproveNotReceivedReport() {
	return useSellerWrite(
		"approve-not-received-report",
		(client, reportId: string) => client.approveNotReceivedReport({ reportId }),
	);
}

export function useRejectNotReceivedReport() {
	return useSellerWrite(
		"reject-not-received-report",
		(client, input: { reportId: string; reason: string }) =>
			client.rejectNotReceivedReport(input),
	);
}

export function useRefundSellerOrder() {
	return useSellerWrite(
		"refund-seller-order",
		(
			client,
			input: {
				orderNo: string;
				amount: MoneyValue;
				reason: string;
				requestId: string;
			},
		) => client.refundSellerOrder(input),
	);
}
