"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { type DefaultErrorText, errorText } from "@hawkr/api/connect/errors";
import { MeasureState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import type { AuthStatus } from "@/lib/auth/session-state";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import {
	fetchHasMeasures,
	fetchMyMeasure,
	fetchMyMeasures,
	type SellerMeasure,
	type SubmitAppealInput,
	submitMeasureAppeal,
	submitMeasureRemediation,
} from "@/lib/seller/measures";
import { useQueryIdentity } from "./useQueryIdentity";

function useMeasuresStatus(): AuthStatus {
	return useAccountStatus();
}

interface UseSellerMeasuresResult {
	records: SellerMeasure[];
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
}

function failureText(
	error: unknown,
	defaults: DefaultErrorText,
): string | null {
	return error ? errorText(error, defaults) : null;
}

export function useSellerMeasures(
	state: MeasureState = MeasureState.UNSPECIFIED,
): UseSellerMeasuresResult {
	const defaults = useDefaultErrorText();
	const identity = useQueryIdentity();
	const status = useMeasuresStatus();
	const query = useQuery({
		queryKey: queryKeys.seller.measureList(identity, { state }),
		queryFn: accountQueryFn(status, () => fetchMyMeasures(state)),
	});
	const records = useMemo(
		() => (status === "signedIn" && query.data) || [],
		[status, query.data],
	);

	return {
		records,
		loading: accountQueryPending(status, query.isLoading),
		error: failureText(query.error, defaults),
		refresh: async () => {
			await query.refetch();
		},
	};
}

export function useHasMeasures(): boolean {
	const identity = useQueryIdentity();
	const status = useMeasuresStatus();
	const query = useQuery({
		queryKey: queryKeys.seller.measureExists(identity),
		queryFn: accountQueryFn(status, () => fetchHasMeasures()),
	});
	return query.data === true;
}

interface UseSellerMeasureResult {
	measure: SellerMeasure | null;

	loading: boolean;
	error: string | null;

	notFound: boolean;
	refetch: () => Promise<void>;
}

export function useSellerMeasure(measureId: string): UseSellerMeasureResult {
	const defaults = useDefaultErrorText();
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	const status = useMeasuresStatus();
	const listKey = queryKeys.seller.measureList(identity, {
		state: MeasureState.UNSPECIFIED,
	});
	const query = useQuery({
		queryKey: queryKeys.seller.measure(identity, measureId),
		queryFn: accountQueryFn(status, () => fetchMyMeasure(measureId)),
		initialData: () =>
			queryClient
				.getQueryData<SellerMeasure[]>(listKey)
				?.find((measure) => measure.id === measureId),
		initialDataUpdatedAt: () =>
			queryClient.getQueryState(listKey)?.dataUpdatedAt,
	});
	const code = query.error ? ConnectError.from(query.error).code : undefined;
	return {
		measure: query.data ?? null,
		loading: query.isPending,
		error: failureText(query.error, defaults),
		notFound: code === Code.NotFound || code === Code.PermissionDenied,
		refetch: async () => {
			await query.refetch();
		},
	};
}

export function useAdoptMeasure(): (latest: SellerMeasure) => void {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	return useCallback(
		(latest) => {
			queryClient.setQueryData(
				queryKeys.seller.measure(identity, latest.id),
				latest,
			);
			queryClient.setQueryData<SellerMeasure[]>(
				queryKeys.seller.measureList(identity, {
					state: MeasureState.UNSPECIFIED,
				}),
				(list) =>
					list?.map((measure) => (measure.id === latest.id ? latest : measure)),
			);
		},
		[queryClient, identity],
	);
}

export function useInvalidateSellerMeasures(): () => Promise<void> {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	return useCallback(
		() =>
			queryClient.invalidateQueries({
				queryKey: queryKeys.seller.measures(identity),
			}),
		[queryClient, identity],
	);
}

export function useSubmitSellerAppeal(): (
	measure: Pick<SellerMeasure, "id" | "etag">,
	input: SubmitAppealInput,
) => Promise<SellerMeasure> {
	const invalidate = useInvalidateSellerMeasures();
	const adopt = useAdoptMeasure();
	return useCallback(
		async (measure, input) => {
			const result = await submitMeasureAppeal(measure, input);
			adopt(result);
			await invalidate();
			return result;
		},
		[invalidate, adopt],
	);
}

export function useSubmitSellerRemediation(): (
	measure: Pick<SellerMeasure, "id" | "etag">,
	input: SubmitAppealInput,
) => Promise<SellerMeasure> {
	const invalidate = useInvalidateSellerMeasures();
	const adopt = useAdoptMeasure();
	return useCallback(
		async (measure, input) => {
			const result = await submitMeasureRemediation(measure, input);
			adopt(result);
			await invalidate();
			return result;
		},
		[invalidate, adopt],
	);
}
