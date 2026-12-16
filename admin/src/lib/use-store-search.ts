"use client";

import { createClient } from "@connectrpc/connect";
import {
	useQuery as useConnectQuery,
	useTransport,
} from "@connectrpc/connect-query";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { skipToken, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import {
	collectAccountIds,
	type FilterTab,
	listStoresRequest,
	mergeStoreLists,
	planStoreSearch,
	STORES_PER_ACCOUNT,
	type StoreSearch,
	textSearchRequest,
} from "./store-search";

export interface UseStoreSearchInput {
	keyword: string;
	tab: FilterTab;
	pageToken: string;
	pageSize: number;

	enabled?: boolean;
}

export function useStoreSearch(input: UseStoreSearchInput) {
	const enabled = input.enabled ?? true;
	const transport = useTransport();
	const clients = useMemo(
		() => ({
			identity: createClient(IdentityAdminService, transport),
			seller: createClient(SellerAdminService, transport),
		}),
		[transport],
	);
	const search: StoreSearch = useMemo(
		() => planStoreSearch(input.keyword),
		[input.keyword],
	);

	const text = useConnectQuery(
		SellerAdminService.method.listStores,
		enabled && search.kind !== "email"
			? textSearchRequest(search, input)
			: skipToken,
	);

	const emailQuery = useQuery({
		queryKey: ["store-search", "email", search, input.tab],
		queryFn:
			enabled && search.kind === "email"
				? async () => {
						const ids = await collectAccountIds(search.email, (request) =>
							clients.identity.listAccounts(request),
						);
						const lists = await Promise.all(
							ids.map(async (accountId) => {
								const res = await clients.seller.listStores(
									listStoresRequest({
										tab: input.tab,
										accountId,
										pageSize: STORES_PER_ACCOUNT,
									}),
								);
								return res.stores;
							}),
						);
						return mergeStoreLists(lists);
					}
				: skipToken,
	});

	if (search.kind === "email") {
		return {
			items: emailQuery.data ?? [],
			nextPageToken: "",
			isLoading: emailQuery.isLoading,
			error: emailQuery.error,
			refetch: () => void emailQuery.refetch(),
		};
	}
	return {
		items: text.data?.stores ?? [],
		nextPageToken: text.data?.nextPageToken ?? "",
		isLoading: text.isLoading,
		error: text.error,
		refetch: () => void text.refetch(),
	};
}
