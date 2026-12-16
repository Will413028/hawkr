"use client";

import { useEffect } from "react";
import { useAuth } from "@/lib/auth/context";
import { roleProperty } from "./events";
import { setUserProperties } from "./gtag";

export function useAnalyticsIdentity(): void {
	const { identity, activeRole, status } = useAuth();

	useEffect(() => {
		if (status === "unknown" || status === "unavailable") return;
		setUserProperties(roleProperty(identity ? activeRole : null));
	}, [identity, activeRole, status]);
}
