import * as React from "react";
import RouteLoadingSkeleton from "@/components/shared/RouteLoadingSkeleton";
import WorkspaceAlign from "@/components/shared/WorkspaceAlign";
import ZoneUnavailable from "@/components/shared/ZoneUnavailable";
import { ACCESS_CLASSES, type RequiredAccess } from "@/lib/auth/redirect";
import { requireZone } from "@/lib/auth/require-zone";
import { ZoneIdentityProvider } from "@/lib/auth/zone-context";

export default function ZoneGate({
	required,
	children,
}: {
	required: RequiredAccess;
	children: React.ReactNode;
}) {
	return (
		<React.Suspense fallback={<ZonePending />}>
			<ZoneGateInner required={required}>{children}</ZoneGateInner>
		</React.Suspense>
	);
}

function ZonePending() {
	return <RouteLoadingSkeleton page variant="workspace" />;
}

async function ZoneGateInner({
	required,
	children,
}: {
	required: RequiredAccess;
	children: React.ReactNode;
}) {
	const zone = await requireZone(required);
	if (zone.kind === "unavailable") {
		return <ZoneUnavailable required={required} />;
	}
	const { workspace } = ACCESS_CLASSES[required];
	if (workspace) {
		return (
			<ZoneIdentityProvider identity={zone.identity} workspace={workspace}>
				<WorkspaceAlign required={required} workspace={workspace}>
					{children}
				</WorkspaceAlign>
			</ZoneIdentityProvider>
		);
	}
	return (
		<ZoneIdentityProvider identity={zone.identity} workspace={workspace}>
			<span data-hk-role-zone-ready={required} hidden />
			{children}
		</ZoneIdentityProvider>
	);
}
