"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useEffect, useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { getCartCouponAvailability } from "@/lib/coupons/availability";
import {
	type CartAvailableCoupon,
	fetchAvailableCoupons,
} from "@/lib/coupons/repo";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseCartCouponsResult {
	coupons: CartAvailableCoupon[];
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

interface SelectedCoupon {
	templateId: string;
	instanceId?: string;
}

function delay(ms: number, signal?: AbortSignal): Promise<void> {
	return new Promise((resolve, reject) => {
		if (signal?.aborted) {
			reject(signal.reason);
			return;
		}
		const timer = window.setTimeout(resolve, ms);
		signal?.addEventListener(
			"abort",
			() => {
				window.clearTimeout(timer);
				reject(signal.reason);
			},
			{ once: true },
		);
	});
}

export function useCartCoupons({
	storeId,
	orderAmount,
	currency,
	selectedCoupon,
	onUnusable,
}: {
	storeId: string | null;
	orderAmount: bigint;
	currency: string | null;
	selectedCoupon?: SelectedCoupon | null;
	onUnusable?: () => void;
}): UseCartCouponsResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const defaults = useDefaultErrorText();

	const enabled =
		Boolean(storeId) && Boolean(currency) && orderAmount > BigInt(0);

	const query = useQuery({
		queryKey: queryKeys.buyer.availableCoupons(identity, {
			storeId: storeId ?? "",
			orderAmount: orderAmount.toString(),
			currency: currency ?? "",
		}),
		queryFn: accountQueryFn(
			status,
			async ({ signal }: { signal?: AbortSignal }) => {
				await delay(300, signal);
				const { records } = await fetchAvailableCoupons({
					storeId: storeId ?? undefined,
					orderAmount,
					currency: currency ?? undefined,
					pageSize: 50,
				});
				return records;
			},
		),
		enabled,
		placeholderData: keepPreviousData,
	});

	const ready =
		status === "signedIn" &&
		enabled &&
		query.isSuccess &&
		!query.isPlaceholderData &&
		!query.isFetching;
	const coupons = useMemo(
		() => (ready ? (query.data ?? []) : []),
		[ready, query.data],
	);
	const selectedTemplateId = selectedCoupon?.templateId;
	const selectedInstanceId = selectedCoupon?.instanceId;

	useEffect(() => {
		if (!ready || !selectedTemplateId || !onUnusable) return;
		const selected = coupons.find(
			(coupon) =>
				(coupon.templateId && selectedTemplateId === coupon.templateId) ||
				(coupon.instanceId && selectedInstanceId === coupon.instanceId),
		);
		if (
			!selected ||
			!getCartCouponAvailability(selected, {
				orderAmount,
			}).usable
		) {
			onUnusable();
		}
	}, [
		ready,
		selectedTemplateId,
		selectedInstanceId,
		onUnusable,
		coupons,
		orderAmount,
	]);

	return {
		coupons,
		loading: accountQueryPending(status, query.isLoading || query.isFetching),
		error: query.error ? errorText(query.error, defaults) : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}
