"use client";

import * as React from "react";
import type { Identity, RoleSlot } from "./storage";

interface ZoneValue {
	identity: Identity;
	workspace: RoleSlot | null;
}

export const ZoneMountRegistryContext =
	React.createContext<React.MutableRefObject<number> | null>(null);

const ZoneContext = React.createContext<ZoneValue | null>(null);

export function ZoneIdentityProvider({
	identity,
	workspace,
	children,
}: ZoneValue & { children: React.ReactNode }) {
	const value = React.useMemo(
		() => ({ identity, workspace }),
		[identity, workspace],
	);
	const registry = React.useContext(ZoneMountRegistryContext);
	React.useEffect(() => {
		if (!registry) return;
		registry.current += 1;
		return () => {
			registry.current -= 1;
		};
	}, [registry]);
	return <ZoneContext.Provider value={value}>{children}</ZoneContext.Provider>;
}

export function useOptionalZone(): ZoneValue | null {
	return React.useContext(ZoneContext);
}
