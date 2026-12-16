"use client";

import * as React from "react";
import type { RoleSlot } from "./active-role";
import { useAuth } from "./context";

interface AuthGateSnapshot {
	activeRole: RoleSlot | null;
}

type GatedAction = (auth: AuthGateSnapshot) => void;

export function useAuthGate(onGuest: () => void): {
	authGate: (action: GatedAction) => void;
	authWaiting: boolean;
} {
	const { status, activeRole } = useAuth();
	const signedIn = status === "signedIn";
	const decided = status === "signedIn" || status === "guest";
	const [pending, setPending] = React.useState<GatedAction | null>(null);
	const onGuestRef = React.useRef(onGuest);
	onGuestRef.current = onGuest;

	React.useEffect(() => {
		if (!decided || !pending) return;
		setPending(null);
		if (signedIn) pending({ activeRole });
		else onGuestRef.current();
	}, [decided, signedIn, activeRole, pending]);

	const authGate = React.useCallback(
		(action: GatedAction) => {
			if (!decided) {
				setPending(() => action);
				return;
			}
			if (!signedIn) {
				onGuestRef.current();
				return;
			}
			action({ activeRole });
		},
		[decided, signedIn, activeRole],
	);

	return { authGate, authWaiting: pending !== null };
}
