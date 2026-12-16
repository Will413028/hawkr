"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorText } from "@hawkr/api/connect/errors";
import { InquiryState } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import {
	fetchMyInquiries,
	fetchMyInquiry,
	fetchPendingInquiryCount,
	type ReplyInput,
	type SellerInquiry,
	type SellerInquiryList,
	submitInquiryReply,
} from "@/lib/seller/inquiries";
import { useQueryIdentity } from "./useQueryIdentity";

const NO_INQUIRIES: SellerInquiry[] = [];

interface UseSellerInquiriesResult {
	records: SellerInquiry[];
	pendingReplyCount: number;
	loading: boolean;
	error: string | null;
}

export function useSellerInquiries(
	state: InquiryState = InquiryState.UNSPECIFIED,
): UseSellerInquiriesResult {
	const defaults = useDefaultErrorText();
	const identity = useQueryIdentity();
	const status = useAccountStatus();
	const query = useQuery({
		queryKey: queryKeys.seller.inquiryList(identity, { state }),
		queryFn: accountQueryFn(status, () => fetchMyInquiries(state)),
	});
	const data: SellerInquiryList | undefined =
		status === "signedIn" ? query.data : undefined;
	return {
		records: data?.inquiries ?? NO_INQUIRIES,
		pendingReplyCount: data?.pendingReplyCount ?? 0,
		loading: accountQueryPending(status, query.isLoading),
		error: query.error ? errorText(query.error, defaults) : null,
	};
}

export function usePendingInquiryCount(): number {
	const identity = useQueryIdentity();
	const status = useAccountStatus();
	const query = useQuery({
		queryKey: queryKeys.seller.inquiryPending(identity),
		queryFn: accountQueryFn(status, () => fetchPendingInquiryCount()),
	});
	return status === "signedIn" ? (query.data ?? 0) : 0;
}

interface UseSellerInquiryResult {
	inquiry: SellerInquiry | null;
	loading: boolean;
	error: string | null;

	notFound: boolean;
	refetch: () => Promise<void>;
}

export function useSellerInquiry(inquiryId: string): UseSellerInquiryResult {
	const defaults = useDefaultErrorText();
	const identity = useQueryIdentity();
	const status = useAccountStatus();
	const query = useQuery({
		queryKey: queryKeys.seller.inquiry(identity, inquiryId),
		queryFn: accountQueryFn(status, () => fetchMyInquiry(inquiryId)),
	});
	const code = query.error ? ConnectError.from(query.error).code : undefined;
	return {
		inquiry: query.data ?? null,
		loading: query.isPending,
		error: query.error ? errorText(query.error, defaults) : null,
		notFound: code === Code.NotFound || code === Code.PermissionDenied,
		refetch: async () => {
			await query.refetch();
		},
	};
}

export function useAdoptInquiry(): (latest: SellerInquiry) => Promise<void> {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	return useCallback(
		async (latest) => {
			queryClient.setQueryData(
				queryKeys.seller.inquiry(identity, latest.id),
				latest,
			);
			await queryClient.invalidateQueries({
				queryKey: queryKeys.seller.inquiries(identity),
			});
		},
		[queryClient, identity],
	);
}

export function useSubmitInquiryReply(): (
	inquiryId: string,
	input: ReplyInput,
) => Promise<SellerInquiry> {
	const adopt = useAdoptInquiry();
	return useCallback(
		async (inquiryId, input) => {
			const result = await submitInquiryReply(inquiryId, input);
			await adopt(result);
			return result;
		},
		[adopt],
	);
}
