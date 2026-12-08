"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { isInvoiceBizCode } from "@/lib/invoices/errorCopy";
import {
	confirmSellerReceiptAuthorization,
	fetchSellerReceiptAuthorization,
	SELLER_INVOICE_BIZ_CODE,
} from "@/lib/invoices/seller-repo";
import type { SellerReceiptAuthorization } from "@/lib/invoices/seller-types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export interface UseSellerReceiptAuthorizationResult {
	authorization: SellerReceiptAuthorization | null;
	loading: boolean;
	error: unknown;
	refresh: () => Promise<void>;
}

export function useSellerReceiptAuthorization(): UseSellerReceiptAuthorizationResult {
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceReceiptAuth(identity),
		queryFn: fetchSellerReceiptAuthorization,
		enabled,
		meta: { isExpectedError: isTaxProfileMissing },
	});

	const taxProfileMissing =
		query.error != null && isTaxProfileMissing(query.error);

	return {
		authorization: enabled
			? (query.data ?? (taxProfileMissing ? NOT_APPROVED_FALLBACK : null))
			: null,
		loading: enabled && query.isLoading,
		error: taxProfileMissing ? null : query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

function isTaxProfileMissing(error: unknown): boolean {
	return isInvoiceBizCode(error, SELLER_INVOICE_BIZ_CODE.TAX_PROFILE_NOT_FOUND);
}

const NOT_APPROVED_FALLBACK: SellerReceiptAuthorization = {
	eligible: false,
	ineligibleReason: "NOT_APPROVED",
	approvalBasisKey: "",
	approvedAt: "",
	approvalValidUntil: "",
	authorizedAt: "",
	consentVersion: "",
	receiptTemplateKey: "",
	version: "0",
	approvalBasisAssetId: "",
	approvalBasisAvailable: false,
	approvalBasisUnavailableReason: "NOT_DESIGNATED",
};

export interface UseConfirmReceiptAuthorizationResult {
	confirm: () => void;
	confirming: boolean;
	error: unknown;
}

export function useConfirmReceiptAuthorization(
	expectedVersion: string,
): UseConfirmReceiptAuthorizationResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: () => confirmSellerReceiptAuthorization({ expectedVersion }),
		onSuccess: async () => {
			await Promise.all([
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceReceiptAuth(identity),
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceOverview(identity),
				}),
			]);
		},
	});

	return {
		confirm: () => mutation.mutate(),
		confirming: mutation.isPending,
		error: mutation.error,
	};
}
