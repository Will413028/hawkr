"use client";

import { StateRefreshHint } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import {
	fetchOrderInvoice,
	INVOICE_BIZ_CODE,
	invoiceBizCode,
} from "@/lib/invoices/buyer-repo";
import type { OrderInvoice } from "@/lib/invoices/types";
import {
	NOTIFICATION_SIGNAL_EVENT,
	type NotificationSignalEventDetail,
} from "@/lib/notifications/events";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export interface UseOrderInvoiceResult {
	invoice: OrderInvoice | null;
	loading: boolean;

	notFound: boolean;

	error: string | null;
	refresh: () => Promise<void>;
}

function isNotApplicable(error: unknown): boolean {
	return invoiceBizCode(error) === INVOICE_BIZ_CODE.DOCUMENT_NOT_FOUND;
}

export function useOrderInvoice(orderNo: string): UseOrderInvoiceResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.orderInvoice(identity, orderNo);

	const invoiceQuery = useQuery({
		queryKey,
		queryFn: accountQueryFn(status, () => fetchOrderInvoice(orderNo)),
		enabled: orderNo.length > 0,
		refetchOnWindowFocus: true,
		meta: { isExpectedError: isNotApplicable },
	});

	React.useEffect(() => {
		if (status !== "signedIn" || !orderNo) return;
		const onNotification = (event: Event) => {
			const detail = (event as CustomEvent<NotificationSignalEventDetail>)
				.detail;
			if (!detail?.hints.includes(StateRefreshHint.ORDER)) return;
			void queryClient.invalidateQueries({ queryKey });
		};
		window.addEventListener(NOTIFICATION_SIGNAL_EVENT, onNotification);
		return () => {
			window.removeEventListener(NOTIFICATION_SIGNAL_EVENT, onNotification);
		};
	}, [status, orderNo, queryClient, queryKey]);

	const error = invoiceQuery.error;
	const notFound = error != null && isNotApplicable(error);

	return {
		invoice: invoiceQuery.data ?? null,
		loading: accountQueryPending(status, invoiceQuery.isLoading),
		notFound,
		error:
			error instanceof Error && !notFound
				? "發票資料載入失敗，請稍後再試。"
				: null,
		refresh: async () => {
			await invoiceQuery.refetch();
		},
	};
}
