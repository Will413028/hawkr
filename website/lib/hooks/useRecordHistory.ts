"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useAuth } from "@/lib/auth/context";
import { queryKeys } from "@/lib/query/keys";
import { pushHistory } from "@/lib/visits/repo";
import { useQueryIdentity } from "./useQueryIdentity";

export function useRecordHistory(): {
	canRecord: boolean;
	record: (productId: string) => void;
} {
	const { activeRole, status } = useAuth();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const mutation = useMutation({
		mutationFn: (productId: string) => pushHistory(productId),
		onSuccess: () => {
			void queryClient.invalidateQueries({
				queryKey: queryKeys.buyer.history(identity, {
					activeRole: activeRole ?? "",
				}),
			});
		},
	});
	return { canRecord: status === "signedIn", record: mutation.mutate };
}
