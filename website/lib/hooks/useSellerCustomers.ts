"use client";

import { errorText } from "@hawkr/api/connect/errors";
import {
	keepPreviousData,
	useInfiniteQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { useCallback, useMemo } from "react";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import {
	type ListCustomersParams,
	listCustomers,
	type SellerCustomer,
} from "@/lib/seller/crm";
import { useCrmStoreId } from "./useCrmStoreId";
import { useQueryIdentity } from "./useQueryIdentity";

export type UseSellerCustomersParams = Omit<ListCustomersParams, "pageToken">;

interface UseSellerCustomersResult {
	data: SellerCustomer[] | null;
	loading: boolean;

	hasMore: boolean;
	loadingMore: boolean;
	loadMore: () => Promise<void>;

	error: string | null;
	refresh: () => Promise<void>;
}

export function useSellerCustomers(
	params: UseSellerCustomersParams = {},
): UseSellerCustomersResult {
	const identity = useQueryIdentity();
	const { storeId, loading: storeLoading, error: storeError } = useCrmStoreId();
	const defaults = useDefaultErrorText();
	const query = useInfiniteQuery({
		queryKey: queryKeys.seller.customers(identity, { storeId, ...params }),
		queryFn: ({ pageParam }) =>
			listCustomers(storeId as string, { ...params, pageToken: pageParam }),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		enabled: identity.activeRole === "seller" && Boolean(storeId),
		staleTime: 30_000,
		refetchOnWindowFocus: false,
		placeholderData: keepPreviousData,
	});
	const data = useMemo(
		() => query.data?.pages.flatMap((page) => page.customers) ?? null,
		[query.data],
	);
	const failure = storeError ?? query.error;
	return {
		data,
		loading: storeLoading || query.isLoading,
		hasMore: query.hasNextPage,
		loadingMore: query.isFetchingNextPage,
		loadMore: async () => {
			await query.fetchNextPage();
		},
		error: failure ? errorText(failure, defaults) : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useInvalidateSellerCustomers(): () => Promise<void> {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	return useCallback(
		() =>
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.customers(identity),
			}),
		[queryClient, identity],
	);
}
