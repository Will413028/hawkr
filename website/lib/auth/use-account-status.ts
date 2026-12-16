"use client";

import { useAuth } from "./context";
import type { AuthStatus } from "./session-state";
import { useOptionalZone } from "./zone-context";

export function useAccountStatus(): AuthStatus {
	const zone = useOptionalZone();
	const { status } = useAuth();
	return zone ? "signedIn" : status;
}
