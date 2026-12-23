"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { storeIdOf } from "@/lib/seller/store";
import { usePostRepo, useSellerDataScope } from "@/lib/seller-data/scope";
import { useQueryIdentity } from "./useQueryIdentity";
import { useSellerSelf } from "./useSellerSelf";

interface UseSellerPostsResult {
	count: number;
	loading: boolean;
}

export function useSellerPosts(options?: {
	enabled?: boolean;
}): UseSellerPostsResult {
	const identity = useQueryIdentity();
	const scope = useSellerDataScope();
	const postRepo = usePostRepo();
	const { data: seller, loading: sellerLoading } = useSellerSelf();
	const sellerId = scope.ownerStoreId ?? storeIdOf(seller);
	const query = useQuery({
		queryKey: scope.keys.posts(sellerId ?? "none", { kind: "count" }),
		queryFn: async () => (await postRepo.fetchPostCounts()).all,
		enabled:
			scope.canRead("posts", identity.activeRole === "seller") &&
			Boolean(sellerId) &&
			(options?.enabled ?? true),
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		count: query.data ?? 0,
		loading: sellerLoading || query.isLoading,
	};
}

export function useRefreshSellerPosts(): () => Promise<void> {
	const queryClient = useQueryClient();
	const scope = useSellerDataScope();
	const { data: seller } = useSellerSelf();
	const sellerId = scope.ownerStoreId ?? storeIdOf(seller);
	return async () => {
		try {
			await queryClient.invalidateQueries({
				queryKey: scope.keys.posts(sellerId ?? "none"),
				refetchType: "all",
			});
		} catch {}
	};
}
