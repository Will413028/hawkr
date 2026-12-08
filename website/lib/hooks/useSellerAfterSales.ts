"use client";

import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { queryKeys } from "@/lib/query/keys";
import {
	type AfterSaleCase,
	buildAfterSaleLookup,
	fetchSellerAfterSales,
} from "@/lib/seller/after-sales";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseSellerAfterSalesResult {
	records: AfterSaleCase[];

	lookup: Map<string, AfterSaleCase>;
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

export function useSellerAfterSales(): UseSellerAfterSalesResult {
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller";
	const query = useQuery({
		queryKey: queryKeys.seller.afterSales(identity, { pageSize: 100 }),
		queryFn: async () => {
			const { records } = await fetchSellerAfterSales({ pageSize: 100 });
			return records;
		},
		enabled,

		placeholderData: [] as AfterSaleCase[],
	});
	const records = useMemo(
		() => (enabled && query.data) || [],
		[enabled, query.data],
	);
	const lookup = useMemo(() => buildAfterSaleLookup(records), [records]);

	return {
		records,
		lookup,
		loading: query.isLoading || query.isPlaceholderData,
		error: query.error instanceof Error ? query.error.message : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}
