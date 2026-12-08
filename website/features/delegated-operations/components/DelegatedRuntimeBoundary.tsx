"use client";

import type * as React from "react";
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
	const segment = pathname.split("/")[2] ?? "";
	const storeId = /^\d{1,19}$/.test(segment) ? segment : null;

	if (!storeId) return <>{children}</>;

	return (
		<DelegatedSessionProvider
			storeId={storeId}
			returnUrl={`${admOrigin}/admin/merchants/${encodeURIComponent(storeId)}`}
			admOrigin={admOrigin}
		>
			<DelegatedWorkspaceFrame storeId={storeId}>
				{children}
			</DelegatedWorkspaceFrame>
		</DelegatedSessionProvider>
	);
}
