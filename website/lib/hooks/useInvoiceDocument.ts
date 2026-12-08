"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import {
	fetchInvoiceDocument,
	INVOICE_BIZ_CODE,
	type InvoiceNotificationResendResult,
	invoiceBizCode,
	newIdempotencyKey,
	resendBuyerInvoiceNotification,
} from "@/lib/invoices/buyer-repo";
import type { InvoiceDocumentDetail } from "@/lib/invoices/types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export interface UseInvoiceDocumentResult {
	detail: InvoiceDocumentDetail | null;
	loading: boolean;
	error: string | null;
}

export function useInvoiceDocument(
	documentId: string,
): UseInvoiceDocumentResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();

	const documentQuery = useQuery({
		queryKey: queryKeys.buyer.invoiceDocument(identity, documentId),
		queryFn: accountQueryFn(status, () => fetchInvoiceDocument(documentId)),
		enabled: documentId.length > 0,
		meta: {
			isExpectedError: (error: unknown) =>
				invoiceBizCode(error) === INVOICE_BIZ_CODE.DOCUMENT_NOT_FOUND,
		},
	});

	return {
		detail: documentQuery.data ?? null,
		loading: accountQueryPending(status, documentQuery.isLoading),
		error:
			documentQuery.error instanceof Error
				? "這份文件可能已被移除，或連結不正確。"
				: null,
	};
}

export interface UseResendInvoiceNotificationResult {
	resend: () => void;
	sending: boolean;

	result: InvoiceNotificationResendResult | null;

	throttled: boolean;

	error: unknown;
}

export function useResendInvoiceNotification(
	documentId: string,
): UseResendInvoiceNotificationResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: () =>
			resendBuyerInvoiceNotification(documentId, newIdempotencyKey()),
		onSuccess: async () => {
			await queryClient.invalidateQueries({
				queryKey: queryKeys.buyer.invoiceDocument(identity, documentId),
			});
		},
	});

	const throttled =
		mutation.error != null &&
		invoiceBizCode(mutation.error) ===
			INVOICE_BIZ_CODE.NOTIFICATION_RESEND_THROTTLED;

	return {
		resend: () => mutation.mutate(),
		sending: mutation.isPending,
		result: mutation.data ?? null,
		throttled,
		error: throttled ? null : mutation.error,
	};
}
