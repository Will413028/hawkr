"use client";

import {
	useInfiniteQuery,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import * as React from "react";
import { fetchProductKpi, type ProductKpi } from "@/lib/products/kpi";
import type {
	ProductCount,
	ProductFilter,
	ProductListPage,
	ProductRepo,
} from "@/lib/products/repo";
import type { ProductListResult } from "@/lib/products/seller-repo";
import { queryKeys } from "@/lib/query/keys";
import { useProductRepo, useSellerDataScope } from "@/lib/seller-data/scope";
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

export const MY_PRODUCTS_PAGE_SIZE = 20;

export function myProductsInfiniteOptions(
	repo: ProductRepo,
	filter: ProductFilter,
	pageSize: number = MY_PRODUCTS_PAGE_SIZE,
) {
	return {
		initialPageParam: "",
		queryFn: ({
			pageParam,
			signal,
		}: {
			pageParam: string;
			signal?: AbortSignal;
		}) => repo.list({ filter, pageSize, pageToken: pageParam, signal }),
		getNextPageParam: (last: ProductListPage) =>
			last.nextPageToken === "" ? undefined : last.nextPageToken,
	};
}

interface UseMyProductsResult {
	products: ProductListPage["products"];
	loading: boolean;
	loadingMore: boolean;
	hasMore: boolean;
	error: unknown;
	loadMore: () => Promise<void>;
	refresh: () => Promise<void>;
}

export function useMyProducts(
	filter: ProductFilter,
	options?: { enabled?: boolean; pageSize?: number },
): UseMyProductsResult {
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const repo = useProductRepo();
	const pageSize = options?.pageSize ?? MY_PRODUCTS_PAGE_SIZE;
	const query = useInfiniteQuery({
		queryKey: scope.keys.products({ list: filter, pageSize }),
		...myProductsInfiniteOptions(repo, filter, pageSize),
		enabled:
			scope.canRead("products", identity.activeRole === "seller") &&
			(options?.enabled ?? true),
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	const pages = query.data;
	const products = React.useMemo(
		() => (pages ? pages.pages.flatMap((page) => page.products) : []),
		[pages],
	);
	return {
		products,
		loading: query.isPending,
		loadingMore: query.isFetchingNextPage,
		hasMore: query.hasNextPage,
		error: query.error,
		loadMore: async () => {
			await query.fetchNextPage();
		},
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useMyProductCount(
	filter?: ProductFilter,
	options?: { enabled?: boolean },
): { data: ProductCount | null; loading: boolean; error: unknown } {
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const repo = useProductRepo();
	const query = useQuery({
		queryKey: scope.keys.products({ count: filter ?? null }),
		queryFn: ({ signal }) => repo.count(filter, { signal }),
		enabled:
			scope.canRead("products", identity.activeRole === "seller") &&
			(options?.enabled ?? true),
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		data: query.data ?? null,
		loading: query.isPending,
		error: query.error,
	};
}

export function useMyProductKpi(options?: { enabled?: boolean }): {
	data: ProductKpi | null;
	loading: boolean;
	error: unknown;
} {
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const repo = useProductRepo();
	const query = useQuery({
		queryKey: scope.keys.products({ kpi: true }),
		queryFn: ({ signal }) => fetchProductKpi(repo, signal),
		enabled:
			scope.canRead("products", identity.activeRole === "seller") &&
			(options?.enabled ?? true),
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		data: query.data ?? null,
		loading: query.isPending,
		error: query.error,
	};
}
