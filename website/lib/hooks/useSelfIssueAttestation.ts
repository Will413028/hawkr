"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAuth } from "@/lib/auth/context";
import { isInvoiceBizCode } from "@/lib/invoices/errorCopy";
import {
	acceptSelfIssueAttestation,
	fetchSelfIssueAttestation,
	SELLER_INVOICE_BIZ_CODE,
} from "@/lib/invoices/seller-repo";
import type { SelfIssueAttestation } from "@/lib/invoices/seller-types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export interface UseSelfIssueAttestationResult {
	attestation: SelfIssueAttestation | null;

	taxProfileMissing: boolean;
	loading: boolean;
	error: unknown;
	refresh: () => Promise<void>;
}

export function useSelfIssueAttestation(): UseSelfIssueAttestationResult {
	const { activeRole } = useAuth();
	const identity = useQueryIdentity();
	const enabled = activeRole === "seller";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceAttestation(identity),
		queryFn: fetchSelfIssueAttestation,
		enabled,
		meta: { isExpectedError: isTaxProfileMissing },
	});

	const missing = query.error != null && isTaxProfileMissing(query.error);

	return {
		attestation: enabled ? (query.data ?? null) : null,
		taxProfileMissing: missing,
		loading: enabled && query.isLoading,
		error: missing ? null : query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

function isTaxProfileMissing(error: unknown): boolean {
	return isInvoiceBizCode(error, SELLER_INVOICE_BIZ_CODE.TAX_PROFILE_NOT_FOUND);
}

export interface UseAcceptSelfIssueAttestationResult {
	accept: () => void;
	accepting: boolean;
	error: unknown;
}

export function useAcceptSelfIssueAttestation(
	currentTermsVersion: string,
): UseAcceptSelfIssueAttestationResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: () => acceptSelfIssueAttestation({ currentTermsVersion }),
		onSuccess: async () => {
			await Promise.all([
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceAttestation(identity),
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceTaxProfile(identity),
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceOverview(identity),
				}),
			]);
		},
	});

	return {
		accept: () => mutation.mutate(),
		accepting: mutation.isPending,
		error: mutation.error,
	};
}
