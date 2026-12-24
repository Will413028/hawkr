"use client";

import { errorText } from "@hawkr/api/connect/errors";
import type {
	Favorite,
	Follow,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import {
	type InfiniteData,
	type UseInfiniteQueryResult,
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAuth } from "@/lib/auth/context";
import type { AuthStatus } from "@/lib/auth/session-state";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { optionalErrorText } from "@/lib/connect/error-text";
import {
	type CouponItem,
	claimCoupon,
	fetchClaimableCampaigns,
	fetchMyCoupons,
	type MyCouponItem,
} from "@/lib/coupons/repo";
import { fetchFavorites, removeFavorite } from "@/lib/favorites/repo";
import { fetchFollowing, setSellerFollow } from "@/lib/follow/repo";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { fetchMemberCards } from "@/lib/member-cards/repo";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import {
	fetchProfile,
	type ProfileEdit,
	updateBuyerAvatar,
	updateProfile,
} from "@/lib/profile/repo";
import { queryKeys } from "@/lib/query/keys";
import {
	clearHistory,
	fetchHistory,
	type HistoryItem,
} from "@/lib/visits/repo";
import { favoriteIdKey } from "./useFavoriteIds";
import { useQueryIdentity } from "./useQueryIdentity";

function useBuyerQueryScope() {
	const { activeRole } = useAuth();
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	return {
		identity,
		activeRole,
		status,
		scope: { activeRole: activeRole ?? "" },
	};
}

function cursorListControls(
	status: AuthStatus,
	query: Pick<
		UseInfiniteQueryResult,
		| "hasNextPage"
		| "isFetchingNextPage"
		| "isLoading"
		| "fetchNextPage"
		| "refetch"
	>,
) {
	return {
		loadMore: async () => {
			if (!query.hasNextPage || query.isFetchingNextPage) return;
			await query.fetchNextPage({ cancelRefetch: false });
		},
		loading: accountQueryPending(status, query.isLoading),
		refresh: async () => {
			await query.refetch();
		},
	};
}

interface CouponState {
	my: MyCouponItem[];
	available: CouponItem[];
}

export function useCoupons() {
	const { identity, status, scope } = useBuyerQueryScope();
	const defaults = useDefaultErrorText();
	const signedIn = status === "signedIn";
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.coupons(identity, scope);
	const query = useQuery({
		queryKey,
		queryFn: accountQueryFn(status, async (): Promise<CouponState> => {
			const [my, available] = await Promise.all([
				fetchMyCoupons({ pageSize: 50 }),
				fetchClaimableCampaigns({ pageSize: 50 })
					.then((page) => page.items)
					.catch(() => []),
			]);
			return { my, available };
		}),
	});
	const claimMutation = useMutation({
		mutationFn: (id: string) => claimCoupon(id),
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey });
		},
	});

	const my = useMemo(
		() => (signedIn && query.data?.my) || [],
		[signedIn, query.data?.my],
	);
	const available = useMemo(
		() => (signedIn && query.data?.available) || [],
		[signedIn, query.data?.available],
	);

	return {
		my,
		available,
		loading: accountQueryPending(status, query.isPending),
		error: query.error ? errorText(query.error, defaults) : null,
		refresh: async () => {
			await query.refetch();
		},
		claim: async (id: string) => {
			await claimMutation.mutateAsync(id);
		},
	};
}

export function useFavorites(options: { enabled?: boolean } = {}) {
	const { identity, status, scope } = useBuyerQueryScope();
	const defaults = useDefaultErrorText();
	const signedIn = status === "signedIn";
	const enabled = options.enabled ?? true;
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.favorites(identity, scope);
	const query = useInfiniteQuery({
		queryKey,
		enabled,
		initialPageParam: "",
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			fetchFavorites({ pageSize: 50, pageToken: pageParam }),
		),
		getNextPageParam: (last) => last.nextPageToken || undefined,
	});
	const removeMutation = useMutation({
		mutationFn: (productId: number | string) => removeFavorite(productId),
		onSuccess: async (_result, productId) => {
			await queryClient.cancelQueries({ queryKey });
			queryClient.setQueryData<
				InfiniteData<{ items: Favorite[]; nextPageToken: string }, string>
			>(
				queryKey,
				(current) =>
					current && {
						...current,
						pages: current.pages.map((page) => ({
							...page,
							items: page.items.filter(
								(it) => it.product?.id !== String(productId),
							),
						})),
					},
			);
			queryClient.setQueryData(favoriteIdKey(identity, productId), false);
		},
	});

	const remove = (productId: number | string) =>
		removeMutation.mutateAsync(productId);

	const items = useMemo(
		() => (signedIn && query.data?.pages.flatMap((page) => page.items)) || [],
		[signedIn, query.data],
	);

	return {
		items,
		hasMore: signedIn && Boolean(query.hasNextPage),
		...cursorListControls(status, query),
		error: optionalErrorText(query.error ?? removeMutation.error, defaults),
		remove,
	};
}

export function useFollowing(options: { enabled?: boolean } = {}) {
	const { identity, status, scope } = useBuyerQueryScope();
	const defaults = useDefaultErrorText();
	const signedIn = status === "signedIn";
	const enabled = options.enabled ?? true;
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.following(identity, scope);
	const query = useInfiniteQuery({
		queryKey,
		enabled,
		initialPageParam: "",
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			fetchFollowing({ size: 50, pageToken: pageParam }),
		),
		getNextPageParam: (last) => last.nextPageToken || undefined,
	});
	const unfollowMutation = useMutation({
		mutationFn: ({ id }: { id: number | string }) => setSellerFollow(id, false),
		onSuccess: async (_result, { id }) => {
			await queryClient.cancelQueries({ queryKey });
			queryClient.setQueryData<
				InfiniteData<{ items: Follow[]; nextPageToken: string }, string>
			>(
				queryKey,
				(current) =>
					current && {
						...current,
						pages: current.pages.map((page) => ({
							...page,
							items: page.items.filter((it) => it.storeId !== String(id)),
						})),
					},
			);
			queryClient.setQueryData(
				queryKeys.buyer.subscription(identity, id),
				false,
			);
		},
	});

	const unfollow = (id: number | string) =>
		unfollowMutation.mutateAsync({ id });

	const items = useMemo(
		() => (signedIn && query.data?.pages.flatMap((page) => page.items)) || [],
		[signedIn, query.data],
	);

	return {
		items,
		hasMore: signedIn && Boolean(query.hasNextPage),
		...cursorListControls(status, query),
		error: optionalErrorText(query.error ?? unfollowMutation.error, defaults),
		unfollow,
	};
}

export function useHistory() {
	const { identity, status, scope } = useBuyerQueryScope();
	const defaults = useDefaultErrorText();
	const signedIn = status === "signedIn";
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.history(identity, scope);
	const query = useInfiniteQuery({
		queryKey,
		initialPageParam: "",
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			fetchHistory({ size: 50, pageToken: pageParam }),
		),
		getNextPageParam: (last) => last.nextPageToken || undefined,
	});
	const clearMutation = useMutation({
		mutationFn: () => clearHistory(),
		onMutate: async () => {
			await queryClient.cancelQueries({ queryKey });
			const previous =
				queryClient.getQueryData<
					InfiniteData<
						{
							items: HistoryItem[];
							nextPageToken: string;
						},
						string
					>
				>(queryKey);
			queryClient.setQueryData(queryKey, {
				pages: [{ items: [], nextPageToken: "" }],
				pageParams: [""],
			});
			return { previous };
		},
		onError: (_e, _v, ctx) => {
			if (ctx) queryClient.setQueryData(queryKey, ctx.previous);
		},
	});

	const clear = () => clearMutation.mutateAsync();

	const items = useMemo(
		() => (signedIn && query.data?.pages.flatMap((page) => page.items)) || [],
		[signedIn, query.data],
	);

	return {
		items,
		hasMore: signedIn && Boolean(query.hasNextPage),
		...cursorListControls(status, query),
		error: optionalErrorText(query.error, defaults),
		clear,
	};
}

export function useMemberCards() {
	const { identity, status, scope } = useBuyerQueryScope();
	const defaults = useDefaultErrorText();
	const signedIn = status === "signedIn";
	const queryKey = queryKeys.buyer.memberCards(identity, scope);
	const query = useInfiniteQuery({
		queryKey,
		initialPageParam: "",
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			fetchMemberCards({ size: 50, pageToken: pageParam }),
		),
		getNextPageParam: (last) => last.nextPageToken || undefined,
	});

	const cards = useMemo(
		() => (signedIn && query.data?.pages.flatMap((page) => page.records)) || [],
		[signedIn, query.data],
	);

	return {
		cards,
		hasMore: signedIn && Boolean(query.hasNextPage),
		...cursorListControls(status, query),
		error: optionalErrorText(query.error, defaults),
	};
}

export function useProfile(options: { enabled?: boolean } = {}) {
	const { identity, status } = useBuyerQueryScope();
	const defaults = useDefaultErrorText();
	const signedIn = status === "signedIn";
	const enabled = options.enabled ?? true;
	const queryClient = useQueryClient();
	const router = useObservedRouter("profile_refresh");
	const queryKey = queryKeys.buyer.profile(identity);
	const query = useQuery({
		queryKey,
		enabled,
		queryFn: accountQueryFn(status, () => fetchProfile()),
	});
	const syncHeader = () => router.refresh();
	const saveMutation = useMutation({
		mutationFn: (body: ProfileEdit) => updateProfile(body, query.data ?? {}),
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey });
			syncHeader();
		},
	});
	const updateAvatar = async (stagedToken: string) => {
		await updateBuyerAvatar(stagedToken, query.data ?? {});
		syncHeader();
	};

	return {
		profile: signedIn ? (query.data ?? null) : null,
		loading: accountQueryPending(status, query.isLoading),
		saving: saveMutation.isPending,
		error: optionalErrorText(query.error ?? saveMutation.error, defaults),
		refresh: async () => {
			await query.refetch();
		},
		save: async (body: ProfileEdit) => {
			await saveMutation.mutateAsync(body);
		},
		updateAvatar,
	};
}
