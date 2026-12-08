"use client";

import * as React from "react";
import RouteLoadingSkeleton from "@/components/shared/RouteLoadingSkeleton";
import { useAuth } from "@/lib/auth/context";
import { defaultPathForRole, type RequiredAccess } from "@/lib/auth/redirect";
import { getActiveRole, type RoleSlot } from "@/lib/auth/storage";
import { useHydrationSafeClientRender } from "@/lib/hooks/useHydrationSafeClientRender";
import { commitDocumentNavigation } from "@/lib/navigation/document-location";

const AUTO_SWITCHED_KEY = "hkui:role-zone:auto-switched";

function autoSwitchLatched(): boolean {
	try {
		return sessionStorage.getItem(AUTO_SWITCHED_KEY) === "1";
	} catch {
		return false;
	}
}

function latchAutoSwitch() {
	try {
		sessionStorage.setItem(AUTO_SWITCHED_KEY, "1");
	} catch {}
}

function unlatchAutoSwitch() {
	try {
		sessionStorage.removeItem(AUTO_SWITCHED_KEY);
	} catch {}
}

export default function WorkspaceAlign({
	required,
	workspace,
	children,
}: {
	required: RequiredAccess;
	workspace: RoleSlot;
	children: React.ReactNode;
}) {
	const { activeRole, status, switchRole } = useAuth();
	const hydrationSafeClientRender = useHydrationSafeClientRender();
	const [ready, setReady] = React.useState(false);
	const roleMatches =
		hydrationSafeClientRender &&
		(activeRole === workspace || getActiveRole() === workspace);

	React.useEffect(() => {
		if (!hydrationSafeClientRender) return;
		if (status !== "signedIn") return;
		if (roleMatches) {
			setReady(true);
			unlatchAutoSwitch();
			return;
		}
		if (!ready && !autoSwitchLatched() && switchRole(workspace)) {
			latchAutoSwitch();
			window.location.reload();
			return;
		}
		commitDocumentNavigation(
			defaultPathForRole(getActiveRole() ?? activeRole),
			true,
		);
	}, [
		hydrationSafeClientRender,
		roleMatches,
		ready,
		activeRole,
		status,
		switchRole,
		workspace,
	]);

	if (!ready && !roleMatches) {
		return <RouteLoadingSkeleton page variant="workspace" />;
	}
	return (
		<>
			<span data-hk-role-zone-ready={required} hidden />
			{children}
		</>
	);
}
