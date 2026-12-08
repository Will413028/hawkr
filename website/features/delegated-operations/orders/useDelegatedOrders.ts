"use client";

import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import * as React from "react";
import { queryKeys } from "@/lib/query/keys";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import {
	canRenderDelegatedWorkspace,
	DELEGATED_PENDING_IDENTITY,
	type DelegatedIdentity,
	delegatedIdentityOf,
} from "../state/session";
import type { DelegatedOrderSearchFilters } from "./filters";
import {
	createDelegatedOrderRepo,
	type DelegatedOrderDetail,
	type DelegatedOrderListResult,
	type DelegatedOrderRepo,
	type DelegatedRecipientContactResult,
	fetchDelegatedOrderStatusTotals,
} from "./repo";

export const DELEGATED_ORDER_PAGE_SIZES = [10, 20, 50] as const;
export const DELEGATED_ORDER_DEFAULT_PAGE_SIZE = 10;

interface DelegatedOrderQueryBase {
	identity: DelegatedIdentity;
	repo: DelegatedOrderRepo | null;

	enabled: boolean;
}

function useDelegatedOrderQueryBase(): DelegatedOrderQueryBase {
	const { summary, state, hasCapability } = useDelegatedSession();
	const storeId = summary?.target.storeId ?? null;
	const repo = React.useMemo(
		() => (storeId ? createDelegatedOrderRepo(storeId) : null),
		[storeId],
	);
	return {
		identity: summary
			? delegatedIdentityOf(summary)
			: DELEGATED_PENDING_IDENTITY,
		repo,
		enabled:
			repo !== null &&
			canRenderDelegatedWorkspace(state) &&
			hasCapability("orders.read"),
	};
}

function requireRepo(repo: DelegatedOrderRepo | null): DelegatedOrderRepo {
	if (!repo) throw new Error("代行訂單資料層尚未就緒（缺少目標店家）");
	return repo;
}

export function useDelegatedOrdersReadable(): boolean {
	return useDelegatedOrderQueryBase().enabled;
}

export interface UseDelegatedOrderListArgs extends DelegatedOrderSearchFilters {
	page: number;
	pageSize: number;

	status: string;
}

export interface UseDelegatedOrderListResult {
	data: DelegatedOrderListResult | undefined;
	loading: boolean;
	refreshing: boolean;
	error: Error | null;
	refresh: () => Promise<void>;
}

export function useDelegatedOrderList({
	page,
	pageSize,
	status,
	keyword,
	dateFrom,
	dateTo,
}: UseDelegatedOrderListArgs): UseDelegatedOrderListResult {
	const { identity, repo, enabled } = useDelegatedOrderQueryBase();
	const query = useQuery({
		queryKey: queryKeys.delegated.orders(identity, {
			kind: "list",
			page,
			pageSize,
			status,
			keyword,
			dateFrom,
			dateTo,
		}),
		queryFn: ({ signal }) =>
			requireRepo(repo).list({
				page,
				pageSize,
				status,
				keyword,
				dateFrom,
				dateTo,
				signal,
			}),
		enabled,
		placeholderData: keepPreviousData,
	});

	return {
		data: enabled ? query.data : undefined,
		loading: query.isLoading,
		refreshing: query.isFetching,
		error: query.error instanceof Error ? query.error : null,
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useDelegatedOrderStatusTotals(
	statuses: readonly string[],
	filters: DelegatedOrderSearchFilters,
): {
	totals: Record<string, number>;
	loading: boolean;
} {
	const { identity, repo, enabled } = useDelegatedOrderQueryBase();
	const query = useQuery({
		queryKey: queryKeys.delegated.orders(identity, {
			kind: "status-totals",
			statuses,
			keyword: filters.keyword,
			dateFrom: filters.dateFrom,
			dateTo: filters.dateTo,
		}),
		queryFn: ({ signal }) =>
			fetchDelegatedOrderStatusTotals(
				requireRepo(repo),
				statuses,
				filters,
				signal,
			),
		enabled,
		placeholderData: keepPreviousData,
	});

	const totals = React.useMemo(
		() => (enabled && query.data) || {},
		[enabled, query.data],
	);

	return {
		totals,
		loading: query.isLoading,
	};
}

export interface UseDelegatedOrderDetailResult {
	order: DelegatedOrderDetail | null;
	loading: boolean;
	error: Error | null;
}

export function useDelegatedOrderDetail(
	orderNo: string | null,
): UseDelegatedOrderDetailResult {
	const { identity, repo, enabled } = useDelegatedOrderQueryBase();
	const query = useQuery({
		queryKey: queryKeys.delegated.order(identity, orderNo ?? "", {
			kind: "detail",
		}),
		queryFn: ({ signal }) =>
			requireRepo(repo).detail(orderNo ?? "", { signal }),
		enabled: enabled && Boolean(orderNo),
	});

	return {
		order: query.data ?? null,
		loading: query.isLoading,
		error: query.error instanceof Error ? query.error : null,
	};
}

export interface UseRevealRecipientContactResult {
	reveal: (args: { orderNo: string; operationReason: string }) => void;
	revealing: boolean;
	error: Error | null;

	contact: DelegatedRecipientContactResult | null;
	reset: () => void;
}

export function useRevealRecipientContact(): UseRevealRecipientContactResult {
	const { repo, enabled } = useDelegatedOrderQueryBase();
	const { registerWriteController } = useDelegatedSession();
	const [contact, setContact] =
		React.useState<DelegatedRecipientContactResult | null>(null);

	const mutation = useMutation({
		mutationFn: async ({
			orderNo,
			operationReason,
		}: {
			orderNo: string;
			operationReason: string;
		}) => {
			if (!enabled) {
				throw new Error("本次代行沒有訂單讀取權限，無法查看完整收件資訊。");
			}
			const controller = new AbortController();
			const unregister = registerWriteController(controller);
			try {
				return await requireRepo(repo).revealRecipientContact(
					orderNo,
					operationReason,
					{ signal: controller.signal },
				);
			} finally {
				unregister();
			}
		},
		onSuccess: (result) => setContact(result),
	});

	const reset = React.useCallback(() => {
		setContact(null);
		mutation.reset();
	}, [mutation.reset]);

	return {
		reveal: (args) => mutation.mutate(args),
		revealing: mutation.isPending,
		error: mutation.error instanceof Error ? mutation.error : null,
		contact,
		reset,
	};
}
