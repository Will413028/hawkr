"use client";

import { useQuery } from "@tanstack/react-query";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { fetchOrder } from "@/lib/orders/repo";
import type { Order } from "@/lib/orders/types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseOrderResult {
	order: Order | null;
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

export function useOrder(orderNo: string | undefined): UseOrderResult {
	const authStatus = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useQuery({
		queryKey: queryKeys.buyer.order(identity, orderNo ?? ""),
		queryFn: accountQueryFn(authStatus, () => fetchOrder(orderNo ?? "")),
		enabled: Boolean(orderNo),
	});

	return {
		order: query.data ?? null,
		loading: accountQueryPending(authStatus, query.isLoading),
		error: query.error instanceof Error ? query.error.message : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}
