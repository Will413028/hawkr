"use client";

import { useQuery } from "@connectrpc/connect-query";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";

export function useAvailableCurrencies() {
	const query = useQuery(IdentityAdminService.method.getSession, {});
	return {
		currencies: query.data?.availableCurrencyCodes ?? [],
		error: query.error,
	};
}
