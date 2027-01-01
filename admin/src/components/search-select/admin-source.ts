"use client";

import { useInfiniteQuery } from "@connectrpc/connect-query";
import {
	type Admin,
	IdentityAdminService,
} from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { skipToken } from "@tanstack/react-query";
import { useEffect } from "react";
import { errorMessage } from "@/lib/error-text";
import type { Choice, SearchResults, SearchSource } from "./types";

const ADMIN_PAGE_SIZE = 100;

function adminChoice(admin: Admin): Choice {
	return { id: admin.id, name: admin.email || "沒有 Email" };
}

function useAllAdmins(enabled: boolean) {
	const query = useInfiniteQuery(
		IdentityAdminService.method.listAdmins,
		enabled ? { pageSize: ADMIN_PAGE_SIZE, pageToken: "" } : skipToken,
		{
			pageParamKey: "pageToken",
			getNextPageParam: (res) => res.nextPageToken || undefined,
		},
	);
	const { hasNextPage, isFetchingNextPage, isError, fetchNextPage } = query;
	useEffect(() => {
		if (hasNextPage && !isFetchingNextPage && !isError) void fetchNextPage();
	}, [hasNextPage, isFetchingNextPage, isError, fetchNextPage]);
	return {
		admins: (query.data?.pages ?? []).flatMap((page) => page.admins),
		loading: query.isLoading || (hasNextPage && !isError),
		error: query.error,
		retry: () => void query.refetch(),
	};
}

function useAdminResults(keyword: string | null): SearchResults {
	const all = useAllAdmins(keyword !== null);
	const needle = keyword?.toLowerCase() ?? "";
	return {
		choices: all.admins
			.filter(
				(admin) =>
					admin.id === keyword || admin.email.toLowerCase().includes(needle),
			)
			.map(adminChoice),
		loading: all.loading,
		error: all.error ? errorMessage(all.error) : "",
		retry: all.retry,
		truncated: false,
	};
}

function useAdminDetails(ids: readonly string[]) {
	const all = useAllAdmins(ids.length > 0);
	return new Map(all.admins.map((admin) => [admin.id, adminChoice(admin)]));
}

export const adminSource: SearchSource = {
	placeholder: "管理員 Email 或 ID，留空列出全部",
	searchOnEmpty: true,
	useResults: useAdminResults,
	useDetails: useAdminDetails,
	usePick: () => async (choice) => choice,
};
