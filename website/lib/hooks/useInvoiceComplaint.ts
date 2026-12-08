"use client";

import { StateRefreshHint } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import {
	fetchInvoiceComplaint,
	INVOICE_BIZ_CODE,
	invoiceBizCode,
} from "@/lib/invoices/buyer-repo";
import type { InvoiceComplaint } from "@/lib/invoices/types";
import {
	NOTIFICATION_SIGNAL_EVENT,
	type NotificationSignalEventDetail,
} from "@/lib/notifications/events";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export interface UseInvoiceComplaintResult {
	complaint: InvoiceComplaint | null;
	loading: boolean;

	notFound: boolean;
	error: string | null;
	refresh: () => Promise<void>;

	replace: (next: InvoiceComplaint) => void;
}

export function useInvoiceComplaint(
	orderNo: string,
	complaintId: string,
): UseInvoiceComplaintResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.orderInvoiceComplaint(
		identity,
		orderNo,
		complaintId,
	);

	const enabled = orderNo.length > 0 && complaintId.length > 0;

	const complaintQuery = useQuery({
		queryKey,
		queryFn: accountQueryFn(status, () =>
			fetchInvoiceComplaint(orderNo, complaintId),
		),
		enabled,
		refetchOnWindowFocus: true,
		meta: {
			isExpectedError: (error: unknown) =>
				invoiceBizCode(error) === INVOICE_BIZ_CODE.COMPLAINT_NOT_FOUND,
		},
	});

	React.useEffect(() => {
		if (!enabled || status !== "signedIn") return;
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
	}, [enabled, status, queryClient, queryKey]);

	const error = complaintQuery.error;
	const notFound =
		error != null &&
		invoiceBizCode(error) === INVOICE_BIZ_CODE.COMPLAINT_NOT_FOUND;

	return {
		complaint: complaintQuery.data ?? null,
		loading: accountQueryPending(status, complaintQuery.isLoading),
		notFound,
		error:
			error instanceof Error && !notFound
				? "申訴案件載入失敗，請稍後再試。"
				: null,
		refresh: async () => {
			await complaintQuery.refetch();
		},
		replace: (next) => {
			queryClient.setQueryData(queryKey, next);
		},
	};
}
