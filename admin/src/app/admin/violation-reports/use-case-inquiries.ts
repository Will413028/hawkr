import { useInfiniteQuery } from "@connectrpc/connect-query";
import type { CaseInquiry } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/case_inquiry_pb";
import { SellerGovernanceAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { useEffect, useMemo } from "react";

const PAGE_SIZE = 100;

export interface CaseInquiriesRead {
	inquiries: CaseInquiry[];

	loading: boolean;
	failed: boolean;
	error: unknown;
	retry: () => void;
}

export function useCaseInquiries(caseId: string): CaseInquiriesRead {
	const query = useInfiniteQuery(
		SellerGovernanceAdminService.method.listCaseInquiries,
		{ caseId, pageSize: PAGE_SIZE, pageToken: "" },
		{
			pageParamKey: "pageToken",
			getNextPageParam: (res) => res.nextPageToken || undefined,
		},
	);
	const { hasNextPage, isFetchingNextPage, isError, fetchNextPage } = query;
	useEffect(() => {
		if (hasNextPage && !isFetchingNextPage && !isError) void fetchNextPage();
	}, [hasNextPage, isFetchingNextPage, isError, fetchNextPage]);
	const pages = query.data?.pages;
	const inquiries = useMemo(
		() => (pages ?? []).flatMap((page) => page.inquiries),
		[pages],
	);
	return {
		inquiries,
		loading: query.isLoading || (hasNextPage && !isError),
		failed: !query.isLoading && isError,
		error: query.error,
		retry: () => void query.refetch(),
	};
}
