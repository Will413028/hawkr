"use client";

import type { Identity } from "./storage";
import { useOptionalZone } from "./zone-context";

export function useZoneIdentity(): Identity {
	const zone = useOptionalZone();
	if (!zone) {
		throw new Error("useZoneIdentity must be used inside a <ZoneGate> zone");
	}
	return zone.identity;
}
