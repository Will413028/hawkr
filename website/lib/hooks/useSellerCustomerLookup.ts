"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { useQuery } from "@tanstack/react-query";
import { queryKeys } from "@/lib/query/keys";
import { getCustomer } from "@/lib/seller/crm";
import { useCrmStoreId } from "./useCrmStoreId";
import { useQueryIdentity } from "./useQueryIdentity";

export interface SellerCustomerProfile {
	id: string;
	name: string;
	avatar?: string;
}

export function useSellerCustomerLookup(
	buyerId: string | number | undefined,
	options: { enabled?: boolean } = {},
): SellerCustomerProfile | null {
	const identity = useQueryIdentity();
	const { storeId } = useCrmStoreId();
	const id = String(buyerId ?? "");
	const query = useQuery({
		queryKey: queryKeys.seller.customerLookup(identity, id),
		queryFn: async (): Promise<SellerCustomerProfile | null> => {
			try {
				const c = await getCustomer(storeId as string, id);
				return { id: c.id, name: c.name, avatar: c.avatar };
			} catch (e) {
				if (ConnectError.from(e).code === Code.NotFound) return null;
				throw e;
			}
		},
		enabled:
			Boolean(id) &&
			Boolean(storeId) &&
			identity.activeRole === "seller" &&
			(options.enabled ?? true),
		staleTime: 5 * 60_000,
		retry: 1,
	});
	return query.data ?? null;
}
