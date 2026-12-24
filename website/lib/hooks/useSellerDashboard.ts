"use client";

import { useQuery } from "@tanstack/react-query";
import { optionalErrorText } from "@/lib/connect/error-text";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import {
	fetchSellerDashboard,
	type SellerDashboard,
} from "@/lib/seller/dashboard";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseSellerDashboardResult {
	data: SellerDashboard | null;
	loading: boolean;

	loadFailed: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

export function useSellerDashboard(options?: {
	enabled?: boolean;
}): UseSellerDashboardResult {
	const identity = useQueryIdentity();
	const defaults = useDefaultErrorText();
	const enabled =
		identity.activeRole === "seller" && (options?.enabled ?? true);
	const query = useQuery({
		queryKey: queryKeys.seller.dashboard(identity),
		queryFn: () => fetchSellerDashboard(),
		enabled,
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		data: query.data ?? null,
		loading: query.isLoading,
		loadFailed: query.isError && query.data === undefined,
		error: optionalErrorText(query.error, defaults),
		refresh: async () => {
			await query.refetch();
		},
	};
}
