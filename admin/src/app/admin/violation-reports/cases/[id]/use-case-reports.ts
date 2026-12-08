import { useInfiniteQuery, useQuery } from "@connectrpc/connect-query";
import {
	type Report,
	SellerGovernanceAdminService,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { useMemo, useState } from "react";
import { SOURCE_REPORTS_MAX } from "@/app/admin/merchants/[id]/violation-measure";
import type { CaseReportsView } from "./CaseSections";

const PAGE_SIZE = 100;

export interface CaseReports {
	view: CaseReportsView;

	loaded: readonly Report[];

	sourceReportIds: string[];

	sourceOverflow: boolean;

	sourcesReady: boolean;
	refetch: () => Promise<unknown>;
}

export function useCaseReports(
	caseId: string,
	scanSources: boolean,
): CaseReports {
	const query = useInfiniteQuery(
		SellerGovernanceAdminService.method.listReports,
		{ caseId, pageSize: PAGE_SIZE, pageToken: "" },
		{
			pageParamKey: "pageToken",
			getNextPageParam: (res) => res.nextPageToken || undefined,
		},
	);
	const sources = useQuery(
		SellerGovernanceAdminService.method.listReports,
		{
			caseId,
			citableAsSource: true,
			pageSize: SOURCE_REPORTS_MAX + 1,
			pageToken: "",
		},
		{ enabled: scanSources },
	);
	const [pageIndex, setPageIndex] = useState(0);
	const pages = query.data?.pages ?? [];
	const loaded = useMemo(() => pages.flatMap((page) => page.reports), [pages]);
	const citable = sources.data?.reports ?? [];

	const { hasNextPage, isError } = query;
	const index = Math.min(pageIndex, Math.max(pages.length - 1, 0));
	return {
		view: {
			status: query.isLoading ? "loading" : isError ? "error" : "ready",
			error: query.error,
			rows: pages[index]?.reports ?? [],
			page: index + 1,
			hasNext: index + 1 < pages.length || hasNextPage,
			onPrevious: () => setPageIndex(Math.max(index - 1, 0)),
			onNext: () => {
				void (async () => {
					if (index + 1 >= pages.length) {
						const res = await query.fetchNextPage();
						if (res.isError) return;
					}
					setPageIndex(index + 1);
				})();
			},
			onRetry: () => void query.refetch(),
		},
		loaded,
		sourceReportIds: citable.slice(0, SOURCE_REPORTS_MAX).map((r) => r.id),
		sourceOverflow: citable.length > SOURCE_REPORTS_MAX,
		sourcesReady: sources.isSuccess,
		refetch: () => Promise.all([query.refetch(), sources.refetch()]),
	};
}
