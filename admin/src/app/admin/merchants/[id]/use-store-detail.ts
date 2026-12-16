import {
	useQuery as useConnectQuery,
	useTransport,
} from "@connectrpc/connect-query";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { PaymentAdminService } from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { SellerPublicService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { skipToken, useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import {
	kycApplicationOf,
	kycApplicationQueryOptions,
	ratingText,
	registrationPollInterval,
} from "./kyc-application";
import { onboardingSummaryOf } from "./onboarding-summary";
import { paymentAccountOf } from "./payment-account";
import { accountEmailOf } from "./store-detail";

export function useStoreDetail(storeId: string) {
	return useConnectQuery(
		SellerAdminService.method.getStore,
		storeId ? { id: storeId } : skipToken,
	);
}

export function useAccountEmail(accountId: string | undefined) {
	const query = useConnectQuery(
		IdentityAdminService.method.getAccount,
		accountId ? { accountId } : skipToken,
	);
	return { value: accountEmailOf(query), retry: () => void query.refetch() };
}

export function useKycApplication(applicationId: string | undefined) {
	const transport = useTransport();
	const query = useQuery({
		...kycApplicationQueryOptions(transport, applicationId),
		refetchInterval: (q) =>
			registrationPollInterval(
				q.state.data?.application?.pendingRegistrationCheck,
				new Date(),
			),
	});
	return { query, value: kycApplicationOf(applicationId, query) };
}

export function usePaymentAccount(storeId: string | undefined) {
	const query = useConnectQuery(
		PaymentAdminService.method.getPaymentAccount,
		storeId ? { storeId } : skipToken,
	);
	return { query, value: paymentAccountOf(query) };
}

export function useStoreOnboarding(storeId: string | undefined) {
	const query = useConnectQuery(
		SellerAdminService.method.getStoreOnboarding,
		storeId ? { storeId } : skipToken,
	);
	return { query, value: onboardingSummaryOf(query) };
}

export function useStoreRating(
	storeCode: string | undefined,
	enabled: boolean,
) {
	const query = useConnectQuery(
		SellerPublicService.method.getStore,
		enabled && storeCode ? { storeCode } : skipToken,
	);
	return ratingText(query.data?.stats);
}

export function useNowUntil(target: Date | undefined): Date {
	const [now, setNow] = useState(() => new Date());
	const targetMs = target?.getTime();
	useEffect(() => {
		if (targetMs === undefined) return;
		const remaining = targetMs - Date.now();
		if (remaining <= 0) {
			setNow(new Date());
			return;
		}
		const timer = setTimeout(() => setNow(new Date()), remaining + 50);
		return () => clearTimeout(timer);
	}, [targetMs]);
	return now;
}
