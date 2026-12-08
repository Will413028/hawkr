"use client";

import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import {
	type CategoryNode,
	fetchCategoryTree,
} from "@/lib/products/seller-repo";
import { queryKeys } from "@/lib/query/keys";

interface UseCategoryTreeResult {
	tree: CategoryNode[];
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

export function useCategoryTree(
	options: { enabled?: boolean } = {},
): UseCategoryTreeResult {
	const query = useQuery({
		queryKey: queryKeys.categories.tree(),
		queryFn: fetchCategoryTree,
		enabled: options.enabled ?? true,
		staleTime: 60 * 60 * 1000,
	});
	const tree = useMemo(() => query.data ?? [], [query.data]);
	return {
		tree,
		loading: query.isPending,
		error: query.error ? "分類暫時無法載入，請稍後再試。" : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}
