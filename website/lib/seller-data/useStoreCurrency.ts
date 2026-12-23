"use client";

import { useQuery } from "@tanstack/react-query";
import { useSellerDataScope, useStorefrontRepo } from "./scope";
import { storeCurrencyOf } from "./store-currency";

export function useStoreCurrency() {
	const scope = useSellerDataScope();
	const storefrontRepo = useStorefrontRepo();
	return useQuery({
		queryKey: [...scope.keys.storefront(), "store-currency"],
		queryFn: async () => storeCurrencyOf(await storefrontRepo.fetchMyStore()),
		staleTime: 5 * 60 * 1000,
		retry: false,
	});
}
