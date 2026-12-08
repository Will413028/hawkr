"use client";

import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useQuery } from "@tanstack/react-query";
import {
	fetchSellerInvoiceDocument,
	fetchSellerInvoiceJob,
	fetchSellerInvoiceOverview,
	listSellerInvoiceDocuments,
	listSellerReceivedInvoiceDocuments,
	type SellerInvoiceDocumentsQuery,
	type SellerReceivedInvoicesQuery,
} from "@/lib/invoices/seller-repo";
import type {
	InvoiceJobInfo,
	SellerInvoiceDocumentDetail,
	SellerInvoiceDocumentsResult,
	SellerInvoiceOverview,
	SellerPagedResult,
	SellerReceivedInvoiceItem,
} from "@/lib/invoices/seller-types";
import { queryKeys } from "@/lib/query/keys";
import { hasCapability, type MyStore } from "@/lib/seller/store";
import { useQueryIdentity } from "./useQueryIdentity";
import { useSellerSelf } from "./useSellerSelf";

interface BlockedQueryBase {
	loading: boolean;
	error: unknown;

	blockedBySuspension: boolean;
	refresh: () => Promise<void>;
}

export interface UseSellerInvoiceOverviewResult extends BlockedQueryBase {
	overview: SellerInvoiceOverview | null;
}

function invoiceManageBlocked(self: MyStore | null): boolean {
	return self !== null && !hasCapability(self, SellerCapability.INVOICE_MANAGE);
}

export function useSellerInvoiceOverview(): UseSellerInvoiceOverviewResult {
	const { data: self } = useSellerSelf();
	const blocked = invoiceManageBlocked(self);
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller" && !blocked;

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceOverview(identity),
		queryFn: fetchSellerInvoiceOverview,
		enabled,
		retry: false,
	});

	return {
		overview: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		blockedBySuspension: blocked,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface UseSellerInvoiceDocumentsResult extends BlockedQueryBase {
	page: SellerInvoiceDocumentsResult | null;
}

export function useSellerInvoiceDocuments(
	params: SellerInvoiceDocumentsQuery,
	options?: { enabled?: boolean },
): UseSellerInvoiceDocumentsResult {
	const { data: self } = useSellerSelf();
	const blocked = invoiceManageBlocked(self);
	const identity = useQueryIdentity();
	const enabled =
		identity.activeRole === "seller" && !blocked && options?.enabled !== false;

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceDocuments(
			identity,
			params as Record<string, unknown>,
		),
		queryFn: () => listSellerInvoiceDocuments(params),
		enabled,
	});

	return {
		page: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		blockedBySuspension: blocked,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface UseSellerInvoiceDocumentResult extends BlockedQueryBase {
	detail: SellerInvoiceDocumentDetail | null;
}

export function useSellerInvoiceDocument(
	documentId: string,
): UseSellerInvoiceDocumentResult {
	const { data: self } = useSellerSelf();
	const blocked = invoiceManageBlocked(self);
	const identity = useQueryIdentity();
	const enabled =
		identity.activeRole === "seller" && !blocked && documentId !== "";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceDocument(identity, documentId),
		queryFn: () => fetchSellerInvoiceDocument(documentId),
		enabled,
	});

	return {
		detail: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		blockedBySuspension: blocked,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface UseSellerReceivedInvoicesResult extends BlockedQueryBase {
	page: SellerPagedResult<SellerReceivedInvoiceItem> | null;
}

export function useSellerReceivedInvoices(
	params: SellerReceivedInvoicesQuery,
	options?: { enabled?: boolean },
): UseSellerReceivedInvoicesResult {
	const { data: self } = useSellerSelf();
	const blocked = invoiceManageBlocked(self);
	const identity = useQueryIdentity();
	const enabled =
		identity.activeRole === "seller" && !blocked && options?.enabled !== false;

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceReceivedDocuments(
			identity,
			params as Record<string, unknown>,
		),
		queryFn: () => listSellerReceivedInvoiceDocuments(params),
		enabled,
	});

	return {
		page: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		blockedBySuspension: blocked,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export interface UseSellerInvoiceJobResult extends BlockedQueryBase {
	job: InvoiceJobInfo | null;
}

export function useSellerInvoiceJob(jobId: string): UseSellerInvoiceJobResult {
	const { data: self } = useSellerSelf();
	const blocked = invoiceManageBlocked(self);
	const identity = useQueryIdentity();
	const enabled = identity.activeRole === "seller" && !blocked && jobId !== "";

	const query = useQuery({
		queryKey: queryKeys.seller.invoiceJob(identity, jobId),
		queryFn: () => fetchSellerInvoiceJob(jobId),
		enabled,
	});

	return {
		job: enabled ? (query.data ?? null) : null,
		loading: enabled && query.isLoading,
		error: query.error,
		blockedBySuspension: blocked,
		refresh: async () => {
			await query.refetch();
		},
	};
}
