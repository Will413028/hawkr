"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { isInvoiceBizCode } from "@/lib/invoices/errorCopy";
import {
	activateSellerProviderAccount,
	fetchSellerProviderAccount,
	putSellerProviderCredentials,
	rotateSellerProviderCredentials,
	SELLER_INVOICE_BIZ_CODE,
	verifySellerProviderAccount,
} from "@/lib/invoices/seller-repo";
import type { SellerProviderAccount } from "@/lib/invoices/seller-types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

function isAccountMissing(error: unknown): boolean {
	return isInvoiceBizCode(
		error,
		SELLER_INVOICE_BIZ_CODE.PROVIDER_ACCOUNT_NOT_FOUND,
	);
}

export interface UseSellerProviderAccountResult {
	account: SellerProviderAccount | null;

	notStarted: boolean;
	loading: boolean;

	error: unknown;
	refresh: () => Promise<void>;
}

export function useSellerProviderAccount(): UseSellerProviderAccountResult {
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceProviderAccount(identity),
		queryFn: fetchSellerProviderAccount,
		enabled,
		meta: { isExpectedError: isAccountMissing },
	});

	const notStarted = query.error != null && isAccountMissing(query.error);

	return {
		account: enabled ? (query.data ?? null) : null,
		notStarted,
		loading: enabled && query.isLoading,
		error: notStarted ? null : query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function providerExpectedVersion(
	account: SellerProviderAccount | null,
): string {
	return account?.version || "0";
}

export interface UseProviderAccountActionsResult {
	saveCredential: (args: { sellerTaxId: string; appKey: string }) => void;
	savingCredential: boolean;
	credentialError: unknown;

	verify: () => void;
	verifying: boolean;
	verifyError: unknown;

	activate: (cutoverAt: string) => void;
	activating: boolean;
	activateError: unknown;

	rotate: (appKey: string) => void;
	rotating: boolean;
	rotateError: unknown;
}

export function useProviderAccountActions(
	expectedVersion: string,
): UseProviderAccountActionsResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const invalidate = async () => {
		await Promise.all([
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.invoiceProviderAccount(identity),
			}),
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.invoiceOverview(identity),
			}),
		]);
	};

	const credential = useMutation({
		mutationFn: (args: { sellerTaxId: string; appKey: string }) =>
			putSellerProviderCredentials({ ...args, expectedVersion }),
		onSuccess: invalidate,
	});

	const verify = useMutation({
		mutationFn: (idempotencyKey: string) =>
			verifySellerProviderAccount({ expectedVersion, idempotencyKey }),
		onSuccess: invalidate,
	});

	const activate = useMutation({
		mutationFn: (cutoverAt: string) =>
			activateSellerProviderAccount({ cutoverAt, expectedVersion }),
		onSuccess: invalidate,
	});

	const rotate = useMutation({
		mutationFn: (appKey: string) =>
			rotateSellerProviderCredentials({ appKey, expectedVersion }),
		onSuccess: invalidate,
	});

	return {
		saveCredential: (args) => credential.mutate(args),
		savingCredential: credential.isPending,
		credentialError: credential.error,

		verify: () => verify.mutate(newVerifyKey()),
		verifying: verify.isPending,
		verifyError: verify.error,

		activate: (cutoverAt) => activate.mutate(cutoverAt),
		activating: activate.isPending,
		activateError: activate.error,

		rotate: (appKey) => rotate.mutate(appKey),
		rotating: rotate.isPending,
		rotateError: rotate.error,
	};
}

function newVerifyKey(): string {
	const random =
		typeof crypto !== "undefined" && "randomUUID" in crypto
			? crypto.randomUUID().replace(/-/g, "")
			: `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 12)}`;
	return `inv-verify-${random}`;
}
