"use client";

import { useMemo } from "react";
import { useAuth } from "@/lib/auth/context";
import { useOptionalZone } from "@/lib/auth/zone-context";
import type { QueryIdentity } from "@/lib/query/keys";

export function useQueryIdentity(): QueryIdentity {
	const { identity, activeRole } = useAuth();
	const zone = useOptionalZone();
	const accountId = zone
		? zone.identity.accountId
		: (identity?.accountId ?? null);
	const role = zone?.workspace ?? activeRole;
	return useMemo(() => ({ accountId, activeRole: role }), [accountId, role]);
}
