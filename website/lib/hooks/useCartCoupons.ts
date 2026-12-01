"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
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
}: {
	storeId: string | null;
	orderAmount: number;
}): UseCartCouponsResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const defaults = useDefaultErrorText();

	const enabled = Boolean(storeId) && orderAmount > 0;

	const query = useQuery({
		queryKey: queryKeys.buyer.availableCoupons(identity, {
			storeId: storeId ?? "",
			orderAmount,
		}),
		queryFn: accountQueryFn(
			status,
			async ({ signal }: { signal?: AbortSignal }) => {
				await delay(300, signal);
				const { records } = await fetchAvailableCoupons({
					storeId: storeId ?? undefined,
					orderAmount,
					pageSize: 50,
				});
				return records;
			},
		),
		enabled,
		placeholderData: keepPreviousData,
	});

	const coupons = useMemo(
		() => (status === "signedIn" && enabled && query.data) || [],
		[status, enabled, query.data],
	);

	return {
		coupons,
		loading: accountQueryPending(status, query.isLoading),
		error: query.error ? errorText(query.error, defaults) : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}
