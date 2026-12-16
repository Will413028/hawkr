"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { useAuth } from "@/lib/auth/context";
import { checkFollowed, setSellerFollow } from "@/lib/follow/repo";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export interface SellerSubscriptionState {
	active: boolean;

	ready: boolean;

	pending: boolean;

	toggle: () => Promise<boolean>;
}

export function useSellerSubscription(
	sellerId: string | number,
	options: { enabled?: boolean } = {},
): SellerSubscriptionState {
	const { activeRole } = useAuth();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const isBuyer = activeRole === "buyer";
	const enabled =
		(options.enabled ?? true) && isBuyer && sellerId != null && sellerId !== "";
	const queryKey = React.useMemo(
		() => queryKeys.buyer.subscription(identity, sellerId),
		[identity, sellerId],
	);

	const query = useQuery({
		queryKey,
		queryFn: () => checkFollowed(sellerId, "seller"),
		enabled,
		placeholderData: false,
	});

	const mutation = useMutation({
		mutationFn: (next: boolean) => setSellerFollow(sellerId, next),
	});
	const togglePendingRef = React.useRef(false);

	const active = enabled ? (query.data ?? false) : false;

	const toggle = React.useCallback(async () => {
		if (togglePendingRef.current) {
			return queryClient.getQueryData<boolean>(queryKey) ?? false;
		}
		togglePendingRef.current = true;
		const before = queryClient.getQueryData<boolean>(queryKey) ?? false;
		const next = !before;
		queryClient.setQueryData(queryKey, next);
		try {
			const result = await mutation.mutateAsync(next);
			queryClient.setQueryData(queryKey, result);
			return result;
		} catch (error) {
			queryClient.setQueryData(queryKey, before);
			throw error;
		} finally {
			togglePendingRef.current = false;
		}
	}, [mutation, queryClient, queryKey]);

	return {
		active,
		ready: enabled ? query.isSuccess : true,
		pending: mutation.isPending,
		toggle,
	};
}
