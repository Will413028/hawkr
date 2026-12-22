"use client";

import type * as React from "react";
import { sessionIdFromPath } from "@/lib/api/delegated-session-id";
import { usePathname } from "@/lib/intl/navigation";
import { DelegatedSessionProvider } from "../state/DelegatedSessionContext";
import DelegatedWorkspaceFrame from "./DelegatedWorkspaceFrame";

export default function DelegatedRuntimeBoundary({
	admOrigin,
	children,
}: {
	admOrigin: string;
	children: React.ReactNode;
}) {
	const pathname = usePathname() ?? "";
	const sessionId = sessionIdFromPath(pathname);

	if (!sessionId) return <>{children}</>;

	return (
		<DelegatedSessionProvider sessionId={sessionId} admOrigin={admOrigin}>
			<DelegatedWorkspaceFrame>{children}</DelegatedWorkspaceFrame>
		</DelegatedSessionProvider>
	);
}
