"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ProductListResult } from "@/lib/products/seller-repo";
import { queryKeys } from "@/lib/query/keys";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseSellerProductsResult {
	data: ProductListResult | null;
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

export function useSellerProducts(
	params?: { page?: number; pageSize?: number; status?: number | string },
	options?: { enabled?: boolean },
): UseSellerProductsResult {
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const query = useQuery({
		queryKey: scope.keys.products(params),
		queryFn: () => scope.repos.products.fetchSellerProducts(params ?? {}),
		enabled:
			scope.canRead("products", identity.activeRole === "seller") &&
			(options?.enabled ?? true),
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		data: query.data ?? null,
		loading: query.isLoading,
		error: query.error instanceof Error ? query.error.message : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useInvalidateSellerProducts(): () => Promise<void> {
	const queryClient = useQueryClient();
	const scope = useSellerDataScope();
	return () =>
		Promise.all([
			queryClient.invalidateQueries({
				queryKey: scope.keys.products(),
			}),
			queryClient.invalidateQueries({
				queryKey: queryKeys.sellers.productsRoot(),
			}),
		]).then(() => undefined);
}
