"use client";

import { useQuery } from "@tanstack/react-query";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import {
	type BuyerInvoiceDocumentsQuery,
	listBuyerInvoiceDocuments,
} from "@/lib/invoices/buyer-repo";
import type { BuyerInvoiceDocumentListResult } from "@/lib/invoices/types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export interface UseBuyerInvoiceDocumentsResult {
	page: BuyerInvoiceDocumentListResult | null;
	loading: boolean;
	error: unknown;
	refresh: () => Promise<void>;
}

export function useBuyerInvoiceDocuments(
	params: BuyerInvoiceDocumentsQuery,
	options?: { enabled?: boolean },
): UseBuyerInvoiceDocumentsResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const enabled = options?.enabled !== false;

	const query = useQuery({
		queryKey: queryKeys.buyer.invoiceDocuments(
			identity,
			params as Record<string, unknown>,
		),
		queryFn: accountQueryFn(status, () => listBuyerInvoiceDocuments(params)),
		enabled,
	});

	return {
		page: status === "signedIn" && enabled ? (query.data ?? null) : null,
		loading: accountQueryPending(status, enabled && query.isLoading),
		error: query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}
