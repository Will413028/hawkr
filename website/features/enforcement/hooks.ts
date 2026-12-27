"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import type {
	Enforcement,
	GetMyEnforcementResponse,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	useInfiniteQuery,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { useCallback, useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { queryKeys } from "@/lib/query/keys";
import { getMyEnforcement, listMyEnforcements } from "./api";

export function useMyEnforcements() {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useInfiniteQuery({
		queryKey: queryKeys.buyer.enforcements(identity),
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			listMyEnforcements(pageParam),
		),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
	});
	const pages = query.data?.pages;
	const enforcements = useMemo(
		() => (pages ?? []).flatMap((p) => p.enforcements),
		[pages],
	);
	return {
		enforcements,
		loading: accountQueryPending(status, query.isPending),
		error: query.error,
		hasMore: query.hasNextPage,
		loadingMore: query.isFetchingNextPage,
		loadMore: () => void query.fetchNextPage(),
		refetch: () => void query.refetch(),
	};
}

export function useMyEnforcement(enforcementId: string) {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const key = queryKeys.buyer.enforcement(identity, enforcementId);
	const query = useQuery({
		queryKey: key,
		queryFn: accountQueryFn(status, () => getMyEnforcement(enforcementId)),
	});
	const adopt = useCallback(
		(latest: Enforcement) => {
			queryClient.setQueryData<Pick<GetMyEnforcementResponse, "enforcement">>(
				key,
				{ enforcement: latest },
			);
			void queryClient.invalidateQueries({
				queryKey: queryKeys.buyer.enforcements(identity),
				exact: true,
			});
		},
		[queryClient, key, identity],
	);
	return {
		enforcement: query.data?.enforcement ?? null,
		loading: accountQueryPending(status, query.isPending),
		error: query.error,
		notFound:
			query.error != null &&
			ConnectError.from(query.error).code === Code.NotFound,
		refetch: () => void query.refetch(),
		adopt,
	};
}
