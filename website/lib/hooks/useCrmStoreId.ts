"use client";

import { isStoreMissing, storeIdOf } from "@/lib/seller/store";
import { useSellerSelf } from "./useSellerSelf";

export function useCrmStoreId(): {
	storeId: string | undefined;
	loading: boolean;
	error: Error | null;
} {
	const { data, loading, error } = useSellerSelf();
	return {
		storeId: storeIdOf(data),
		loading,
		error: error && !isStoreMissing(error) ? error : null,
	};
}
