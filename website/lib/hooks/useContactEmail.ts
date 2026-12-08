"use client";

import { useQuery } from "@tanstack/react-query";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { queryKeys } from "@/lib/query/keys";
import {
	type AccountContactEmail,
	fetchContactEmail,
} from "@/lib/seller/contact-email";

interface UseContactEmailResult {
	contact: AccountContactEmail | null;
	loading: boolean;
	error: Error | null;
	refetch: () => Promise<unknown>;
}

export function useContactEmail(): UseContactEmailResult {
	const identity = useQueryIdentity();
	const query = useQuery({
		queryKey: queryKeys.seller.contactEmail(identity),
		queryFn: fetchContactEmail,
		staleTime: 30_000,
	});
	return {
		contact: query.data ?? null,
		loading: query.isLoading,
		error: query.error,
		refetch: query.refetch,
	};
}
