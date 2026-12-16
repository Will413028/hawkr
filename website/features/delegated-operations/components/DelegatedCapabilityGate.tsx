"use client";

import type * as React from "react";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import DelegatedAreaUnauthorized from "./DelegatedAreaUnauthorized";

export default function DelegatedCapabilityGate({
	capability,
	reason,
	backSegment,
	backLabel,
	children,
}: {
	capability: string;
	reason: string;

	backSegment?: string;
	backLabel?: string;
	children: React.ReactNode;
}) {
	const { hasCapability, summary } = useDelegatedSession();
	const storeId = summary?.target.storeId ?? "";
	return (
		<DelegatedCapabilityGateView
			granted={hasCapability(capability)}
			reason={reason}
			backHref={
				backSegment && storeId
					? `/adm/${encodeURIComponent(storeId)}/${backSegment}`
					: undefined
			}
			backLabel={backLabel}
		>
			{children}
		</DelegatedCapabilityGateView>
	);
}

export function DelegatedCapabilityGateView({
	granted,
	reason,
	backHref,
	backLabel,
	children,
}: {
	granted: boolean;
	reason: string;
	backHref?: string;
	backLabel?: string;
	children: React.ReactNode;
}) {
	if (granted) return <>{children}</>;
	return (
		<DelegatedAreaUnauthorized
			reason={reason}
			backHref={backHref}
			backLabel={backLabel}
		/>
	);
}
