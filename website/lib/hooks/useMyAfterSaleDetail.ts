"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import {
	fetchAfterSaleArbitration,
	fetchMyAfterSaleDetail,
} from "@/lib/after-sales/buyer-repo";
import { afterSaleIsAppealLocked } from "@/lib/after-sales/status";
import type {
	AfterSaleArbitration,
	AfterSaleDetail,
} from "@/lib/after-sales/types";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

interface AfterSaleDetailData {
	detail: AfterSaleDetail;

	arbitration: AfterSaleArbitration | null;
}

interface UseMyAfterSaleDetailResult {
	data: AfterSaleDetailData | null;
	loading: boolean;
	error: string | null;
}

export function useMyAfterSaleDetail(
	caseNo: string,
): UseMyAfterSaleDetailResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useQuery({
		queryKey: queryKeys.buyer.afterSale(identity, caseNo),
		queryFn: accountQueryFn(status, async (): Promise<AfterSaleDetailData> => {
			const detail = await fetchMyAfterSaleDetail(caseNo);
			let arbitration: AfterSaleArbitration | null = null;
			if (afterSaleIsAppealLocked(detail.appealState)) {
				try {
					arbitration = await fetchAfterSaleArbitration(caseNo);
				} catch {
					arbitration = null;
				}
			}
			return { detail, arbitration };
		}),
		enabled: Boolean(caseNo),
		staleTime: 30_000,
	});
	return {
		data: query.data ?? null,
		loading: accountQueryPending(status, query.isLoading),
		error: query.error instanceof Error ? query.error.message : null,
	};
}

export function useInvalidateMyAfterSaleDetail(): (
	caseNo: string,
) => Promise<void> {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	return useCallback(
		(caseNo) =>
			queryClient.invalidateQueries({
				queryKey: queryKeys.buyer.afterSale(identity, caseNo),
			}),
		[queryClient, identity],
	);
}
