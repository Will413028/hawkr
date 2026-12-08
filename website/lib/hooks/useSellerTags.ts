"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { type CustomerTag, listTags } from "@/lib/seller/crm";
import { useCrmStoreId } from "./useCrmStoreId";
import { useQueryIdentity } from "./useQueryIdentity";

const NO_TAGS: CustomerTag[] = [];

interface UseSellerTagsResult {
	tags: CustomerTag[];

	error: string | null;
}

export function useSellerTags(): UseSellerTagsResult {
	const identity = useQueryIdentity();
	const { storeId, error: storeError } = useCrmStoreId();
	const defaults = useDefaultErrorText();
	const query = useQuery({
		queryKey: queryKeys.seller.tags(identity),
		queryFn: () => listTags(storeId as string),
		enabled: identity.activeRole === "seller" && Boolean(storeId),
		staleTime: 60_000,
	});
	const failure = storeError ?? query.error;
	return useMemo(
		() => ({
			tags: query.data ?? NO_TAGS,
			error: failure ? errorText(failure, defaults) : null,
		}),
		[query.data, failure, defaults],
	);
}
