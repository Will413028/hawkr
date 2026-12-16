import { useInfiniteQuery } from "@connectrpc/connect-query";
import { SellerGovernanceAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import type { Measure } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/measure_pb";
import { useEffect, useMemo } from "react";

const PAGE_SIZE = 100;

export interface AllMeasures {
	measures: Measure[];

	loading: boolean;

	failed: boolean;
	error: unknown;
	retry: () => void;
}

export function useAllMeasures(
	filter:
		| { sourceCaseId: string }
		| { sourceReportId: string }
		| { sourceAuthorityOrderId: string },
	options: { fresh?: boolean } = {},
): AllMeasures {
	const query = useInfiniteQuery(
		SellerGovernanceAdminService.method.listMeasures,
		{ ...filter, pageSize: PAGE_SIZE, pageToken: "" },
		{
			pageParamKey: "pageToken",
			getNextPageParam: (res) => res.nextPageToken || undefined,
			...(options.fresh ? { staleTime: 0, refetchOnMount: "always" } : {}),
		},
	);
	const { hasNextPage, isFetchingNextPage, isError, fetchNextPage } = query;
	useEffect(() => {
		if (hasNextPage && !isFetchingNextPage && !isError) void fetchNextPage();
	}, [hasNextPage, isFetchingNextPage, isError, fetchNextPage]);
	const reading = options.fresh ? query.isFetching : query.isLoading;
	const pages = query.data?.pages;
	const measures = useMemo(
		() => (pages ?? []).flatMap((page) => page.measures),
		[pages],
	);
	return {
		measures,
		loading: reading || (hasNextPage && !isError),
		failed: !reading && isError,
		error: query.error,
		retry: () => void query.refetch(),
	};
}
