"use client";

import { useQuery } from "@tanstack/react-query";
import { useSellerDataScope } from "./scope";
import { storeCurrencyOf } from "./store-currency";

export function useStoreCurrency() {
	const scope = useSellerDataScope();
	return useQuery({
		queryKey: [...scope.keys.storefront(), "store-currency"],
		queryFn: async () =>
			storeCurrencyOf(await scope.repos.storefront.fetchMyStore()),
		staleTime: 5 * 60 * 1000,
		retry: false,
	});
}
