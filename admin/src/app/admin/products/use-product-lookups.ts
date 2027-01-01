"use client";

import { useQuery } from "@connectrpc/connect-query";
import { CatalogPublicService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { useMemo } from "react";
import { categoryNames } from "./product-list";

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
