"use client";

import type {
	ClosedStorePayout,
	GetMyOnboardingResponse,
	KYCApplication,
	PaymentAccount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAuth } from "@/lib/auth/context";
import { queryKeys } from "@/lib/query/keys";
import { fetchMyKyc } from "@/lib/seller/kyc";
import {
	fetchMyOnboarding,
	refreshMyPaymentAccount,
} from "@/lib/seller/onboarding-summary";
import {
	fetchMyClosedStorePayouts,
	fetchMyPaymentAccount,
	refreshClosedStorePaymentAccount,
} from "@/lib/seller/payment-account";
import { confirmPaymentReturn } from "@/lib/seller/payment-onboarding";
import { isStoreMissing, type MyStore, storeIdOf } from "@/lib/seller/store";
import { useSellerDataScope, useStorefrontRepo } from "@/lib/seller-data/scope";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseSellerSelfResult {
	data: MyStore | null;
	loading: boolean;

	error: Error | null;
	refresh: () => Promise<void>;
}

export function useSellerSelf(
	options: { enabled?: boolean } = {},
): UseSellerSelfResult {
	const { hasSeller, status } = useAuth();
	const scope = useSellerDataScope();
	const storefrontRepo = useStorefrontRepo();
	const query = useQuery({
		queryKey: scope.keys.storefront(),
		queryFn: () => storefrontRepo.fetchMyStore(),
		enabled:
			scope.canRead("storefront", hasSeller) && (options.enabled ?? true),
		staleTime: 30_000,
		meta: { isExpectedError: isStoreMissing },
	});
	return {
		data: query.data ?? null,
		loading: scope.hasCapability("account.profile")
			? accountQueryPending(status, query.isLoading)
			: query.isLoading,
		error: query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useMyStoreId(options?: {
	enabled?: boolean;
}): string | undefined {
	return storeIdOf(useSellerSelf(options).data);
}

export function useClosedStorePayouts(): {
	stores: ClosedStorePayout[] | null;
	loading: boolean;
	error: Error | null;
	refetch: () => Promise<unknown>;
} {
	const { status } = useAuth();
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	const query = useQuery({
		queryKey: queryKeys.seller.closedStorePayouts(identity),
		queryFn: accountQueryFn(status, () => fetchMyClosedStorePayouts()),
		enabled: scope.hasCapability("account.profile"),
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		stores: query.data ?? null,
		loading: accountQueryPending(status, query.isLoading),
		error: query.error,
		refetch: query.refetch,
	};
}

export function useInvalidateSellerSelf(): () => Promise<void> {
	const queryClient = useQueryClient();
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	return async () => {
		await Promise.all([
			queryClient.invalidateQueries({ queryKey: scope.keys.storefront() }),
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.kyc(identity),
			}),
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.onboarding(identity),
			}),
		]);
	};
}

interface UseMyKycResult {
	application: KYCApplication | null;
	loading: boolean;
	error: Error | null;
}

function useMyKycQuery<T>(
	select: (app: KYCApplication | null) => T,
	enabledOption: boolean | undefined,
) {
	const { hasSeller } = useAuth();
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	return useQuery({
		queryKey: queryKeys.seller.kyc(identity),
		queryFn: () => fetchMyKyc(),
		select,
		enabled:
			scope.hasCapability("account.profile") &&
			hasSeller &&
			(enabledOption ?? true),
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
}

export function useMyKyc(options?: { enabled?: boolean }): UseMyKycResult {
	const query = useMyKycQuery((app) => app, options?.enabled);
	return {
		application: query.data ?? null,
		loading: query.isLoading,
		error: query.error,
	};
}

export function useSetMyKyc(): (application: KYCApplication | null) => void {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	return (application) => {
		queryClient.setQueryData(queryKeys.seller.kyc(identity), application);
		void queryClient.invalidateQueries({
			queryKey: queryKeys.seller.onboarding(identity),
		});
	};
}

interface UseMyPaymentAccountResult {
	account: PaymentAccount | null;
	loading: boolean;
	error: Error | null;
	refetch: () => Promise<unknown>;
}

export function useMyPaymentAccount(options?: {
	enabled?: boolean;
}): UseMyPaymentAccountResult {
	const { hasSeller } = useAuth();
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	const wanted =
		scope.hasCapability("account.profile") &&
		hasSeller &&
		(options?.enabled ?? true);
	const self = useSellerSelf({ enabled: wanted });
	const storeId = storeIdOf(self.data);
	const query = useQuery({
		queryKey: queryKeys.seller.paymentAccount(identity),
		queryFn: () => fetchMyPaymentAccount(storeId as string),
		enabled: wanted && storeId !== undefined,
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		account: query.data ?? null,
		loading: query.isLoading || (wanted && self.loading),
		error: query.error ?? (wanted ? self.error : null),
		refetch:
			storeId === undefined
				? self.refresh
				: (query.refetch as () => Promise<unknown>),
	};
}

interface UseMyOnboardingResult {
	onboarding: GetMyOnboardingResponse | null;
	loading: boolean;
	error: Error | null;
	refetch: () => Promise<unknown>;
}

export function useMyOnboarding(options?: {
	enabled?: boolean;
}): UseMyOnboardingResult {
	const { hasSeller } = useAuth();
	const scope = useSellerDataScope();
	const identity = useQueryIdentity();
	const enabled =
		scope.hasCapability("account.profile") &&
		hasSeller &&
		(options?.enabled ?? true);
	const query = useQuery({
		queryKey: queryKeys.seller.onboarding(identity),
		queryFn: () => fetchMyOnboarding(),
		enabled,
		staleTime: 30_000,
		refetchOnWindowFocus: true,
	});
	return {
		onboarding: query.data ?? null,
		loading: query.isLoading,
		error: query.error,
		refetch: enabled ? query.refetch : skipRefetch,
	};
}

const skipRefetch = (): Promise<void> => Promise.resolve();

export function useRefreshPaymentAccount(
	closedStoreId?: string,
): () => Promise<void> {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	const ownStoreId = useMyStoreId({ enabled: !closedStoreId });
	return React.useCallback(() => {
		const refreshAccount = closedStoreId
			? () => refreshClosedStorePaymentAccount(closedStoreId)
			: ownStoreId
				? () => refreshMyPaymentAccount(ownStoreId)
				: null;
		if (!refreshAccount) return Promise.resolve();
		return confirmPaymentReturn({
			refreshAccount,
			readAccount: () =>
				Promise.all(
					(closedStoreId
						? [queryKeys.seller.closedStorePayouts(identity)]
						: [
								queryKeys.seller.onboarding(identity),
								queryKeys.seller.paymentAccount(identity),
							]
					).map((queryKey) => queryClient.invalidateQueries({ queryKey })),
				),
		});
	}, [queryClient, identity, closedStoreId, ownStoreId]);
}
