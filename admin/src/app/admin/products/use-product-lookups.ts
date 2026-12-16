"use client";

import { skipToken, useQuery } from "@connectrpc/connect-query";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { CatalogPublicService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { useMemo } from "react";
import { categoryNames, storeNames } from "./product-list";

const CATEGORY_STALE_MS = 60 * 60_000;

export function useCategoryNames() {
	const query = useQuery(
		CatalogPublicService.method.listCategories,
		{},
		{ staleTime: CATEGORY_STALE_MS },
	);
	const names = useMemo(
		() => categoryNames(query.data?.categories ?? []),
		[query.data],
	);
	return { names, isError: query.isError };
}

export function useStoreNames(storeIds: readonly string[]) {
	const unique = useMemo(() => [...new Set(storeIds)], [storeIds]);
	const query = useQuery(
		SellerAdminService.method.batchGetStores,
		unique.length > 0 ? { ids: unique } : skipToken,
	);
	const names = useMemo(
		() => storeNames(query.data?.stores ?? []),
		[query.data],
	);
	return { names, isError: query.isError };
}
