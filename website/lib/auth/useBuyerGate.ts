"use client";

import * as React from "react";
import { useAuth } from "@/lib/auth/context";
import { useAppUiStore } from "@/lib/state/app-ui-store";
import { useAuthGate } from "./useAuthGate";

export function useBuyerGate(onGuest: () => void): {
	buyerGate: (action: (switched: boolean) => void) => void;
	authWaiting: boolean;
} {
	const { authGate, authWaiting } = useAuthGate(onGuest);
	const { switchRole } = useAuth();
	const openSwitchToBuyer = useAppUiStore((state) => state.openSwitchToBuyer);
	const buyerGate = React.useCallback(
		(action: (switched: boolean) => void) => {
			authGate(({ activeRole }) => {
				if (activeRole === "seller") {
					openSwitchToBuyer(() => {
						if (switchRole("buyer")) action(true);
					});
					return;
				}
				action(false);
			});
		},
		[authGate, openSwitchToBuyer, switchRole],
	);

	return { buyerGate, authWaiting };
}
