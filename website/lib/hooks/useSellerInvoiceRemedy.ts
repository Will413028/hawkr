"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";
import { isInvoiceBizCode } from "@/lib/invoices/errorCopy";
import {
	fetchSellerInvoiceComplaint,
	fetchSellerTaxProfile,
	listOrderExternalIssuances,
	listSellerInvoiceComplaints,
	reportExternalIssuance,
	requestSellerTaxExtension,
	respondSellerInvoiceComplaint,
	SELLER_INVOICE_BIZ_CODE,
	type SellerComplaintAction,
	saveSellerTaxProfileDraft,
	submitSellerTaxProfile,
} from "@/lib/invoices/seller-repo";
import type {
	InvoiceJobInfo,
	SellerInvoiceComplaint,
	SellerPagedResult,
	SellerTaxIdentityInput,
	SellerTaxProfile,
} from "@/lib/invoices/seller-types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

function isTaxProfileMissing(error: unknown): boolean {
	return isInvoiceBizCode(error, SELLER_INVOICE_BIZ_CODE.TAX_PROFILE_NOT_FOUND);
}

export interface UseSellerTaxProfileResult {
	profile: SellerTaxProfile | null;

	notStarted: boolean;
	loading: boolean;

	error: unknown;
	refresh: () => Promise<void>;
}

export function useSellerTaxProfile(): UseSellerTaxProfileResult {
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceTaxProfile(identity),
		queryFn: fetchSellerTaxProfile,
		enabled,
		meta: { isExpectedError: isTaxProfileMissing },
	});

	const notStarted = query.error != null && isTaxProfileMissing(query.error);

	return {
		profile: enabled ? (query.data ?? null) : null,
		notStarted,
		loading: enabled && query.isLoading,
		error: notStarted ? null : query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface UseOrderExternalIssuancesResult {
	records: InvoiceJobInfo[];
	loading: boolean;
	error: unknown;
	refresh: () => Promise<void>;
}

export function useOrderExternalIssuances(
	orderNo: string,
): UseOrderExternalIssuancesResult {
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller" && orderNo !== "";

	const query = useQuery({
		queryKey: queryKeys.seller.orderExternalIssuances(identity, orderNo),
		queryFn: () => listOrderExternalIssuances(orderNo),
		enabled,
	});

	const records = useMemo(
		() => (enabled && query.data?.records) || [],
		[enabled, query.data?.records],
	);

	return {
		records,
		loading: enabled && query.isLoading,
		error: query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface UseSubmitSellerTaxProfileResult {
	submit: (acceptedTerms: boolean) => void;
	submitting: boolean;

	error: unknown;
}

export function useSubmitSellerTaxProfile(
	expectedVersion: string,
): UseSubmitSellerTaxProfileResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: (acceptedTerms: boolean) =>
			submitSellerTaxProfile({ expectedVersion, acceptedTerms }),
		onSuccess: async () => {
			await Promise.all([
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
		submit: (acceptedTerms: boolean) => mutation.mutate(acceptedTerms),
		submitting: mutation.isPending,
		error: mutation.error,
	};
}

export interface UseSaveTaxDraftResult {
	save: (args: {
		taxIdentity: SellerTaxIdentityInput;
		evidenceObjectKeys: string[];
		evidenceStagedTokens: string[];
	}) => void;
	saving: boolean;
	error: unknown;
	succeeded: boolean;
	reset: () => void;
}

export function useSaveSellerTaxDraft(
	expectedVersion: string,
): UseSaveTaxDraftResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: (args: {
			taxIdentity: SellerTaxIdentityInput;
			evidenceObjectKeys: string[];
			evidenceStagedTokens: string[];
		}) => saveSellerTaxProfileDraft({ ...args, expectedVersion }),
		onSuccess: async () => {
			await Promise.all([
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
		save: (args) => mutation.mutate(args),
		saving: mutation.isPending,
		error: mutation.error,
		succeeded: mutation.isSuccess,
		reset: () => mutation.reset(),
	};
}

export interface UseRequestExtensionResult {
	request: (reason: string) => void;
	requesting: boolean;
	error: unknown;
	succeeded: boolean;
}

export function useRequestSellerTaxExtension(
	expectedVersion: string,
): UseRequestExtensionResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: (reason: string) =>
			requestSellerTaxExtension({ reason, expectedVersion }),
		onSuccess: async () => {
			await Promise.all([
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
		request: (reason) => mutation.mutate(reason),
		requesting: mutation.isPending,
		error: mutation.error,
		succeeded: mutation.isSuccess,
	};
}

export interface UseRespondComplaintResult {
	respond: (args: { action: SellerComplaintAction; note: string }) => void;
	responding: boolean;
	error: unknown;
	succeeded: boolean;
	reset: () => void;
}

export function useRespondSellerInvoiceComplaint(
	complaintId: string,
	expectedVersion: string,
): UseRespondComplaintResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: (args: { action: SellerComplaintAction; note: string }) =>
			respondSellerInvoiceComplaint({ complaintId, expectedVersion, ...args }),
		onSuccess: async () => {
			await Promise.all([
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceComplaint(identity, complaintId),
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller
						.invoiceComplaints(identity)
						.slice(0, -1) as unknown as readonly string[],
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceOverview(identity),
				}),
			]);
		},
	});

	return {
		respond: (args) => mutation.mutate(args),
		responding: mutation.isPending,
		error: mutation.error,
		succeeded: mutation.isSuccess,
		reset: () => mutation.reset(),
	};
}

export interface UseSellerInvoiceComplaintsResult {
	page: SellerPagedResult<SellerInvoiceComplaint> | null;
	loading: boolean;
	error: unknown;
	refresh: () => Promise<void>;
}

export function useSellerInvoiceComplaints(params: {
	view: string;
	page?: number;
	pageSize?: number;
}): UseSellerInvoiceComplaintsResult {
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceComplaints(
			identity,
			params as Record<string, unknown>,
		),
		queryFn: () => listSellerInvoiceComplaints(params),
		enabled,
	});

	return {
		page: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface UseSellerInvoiceComplaintResult {
	complaint: SellerInvoiceComplaint | null;
	loading: boolean;
	error: unknown;
	refresh: () => Promise<void>;
}

export function useSellerInvoiceComplaint(
	complaintId: string,
): UseSellerInvoiceComplaintResult {
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller" && complaintId !== "";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceComplaint(identity, complaintId),
		queryFn: () => fetchSellerInvoiceComplaint(complaintId),
		enabled,
	});

	return {
		complaint: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface ReportExternalIssuanceArgs {
	invoiceNumber: string;
	invoiceDate: string;
	note: string;
}

export interface UseReportExternalIssuanceResult {
	report: (args: ReportExternalIssuanceArgs) => void;
	reporting: boolean;
	error: unknown;
	succeeded: boolean;

	inProgress: boolean;
	reset: () => void;
}

export function useReportExternalIssuance(args: {
	jobId: string;
	orderNo: string;
	expectedVersion: string;
}): UseReportExternalIssuanceResult {
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();

	const mutation = useMutation({
		mutationFn: (input: ReportExternalIssuanceArgs) =>
			reportExternalIssuance({
				jobId: args.jobId,
				expectedVersion: args.expectedVersion,
				...input,
			}),
		onSuccess: async () => {
			await Promise.all([
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceJob(identity, args.jobId),
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.orderExternalIssuances(
						identity,
						args.orderNo,
					),
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller
						.invoiceDocuments(identity)
						.slice(0, -1) as unknown as readonly string[],
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.seller.invoiceOverview(identity),
				}),
			]);
		},
	});

	const inProgress =
		mutation.error != null &&
		isInvoiceBizCode(
			mutation.error,
			SELLER_INVOICE_BIZ_CODE.OPERATION_IN_PROGRESS,
		);

	return {
		report: (input) => mutation.mutate(input),
		reporting: mutation.isPending,
		error: inProgress ? null : mutation.error,
		succeeded: mutation.isSuccess,
		inProgress,
		reset: () => mutation.reset(),
	};
}
