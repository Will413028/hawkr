"use client";

import * as React from "react";
import AutoHideNavShell from "@/components/shared/AutoHideNavShell";
import type { MegaMenuDynamicLinks } from "@/components/shared/MegaMenu";
import LegacyNavbar from "@/components/shared/Navbar";
import { SellerHeaderLoader } from "@/components/shared/SellerNavbarLoader";
import { useAuth } from "@/lib/auth/context";
import { usePathname } from "@/lib/intl/navigation";
import { isDelegatedWorkspacePath } from "@/lib/navigation/delegated-workspace";
import { markAppEntry, recordPathname } from "@/lib/navigation/history-marker";
import { isStandaloneFlowPath } from "@/lib/navigation/standalone-flow";
import { EARNINGS_PATH } from "@/lib/seller/earnings-path";

interface RoleAwareNavbarProps {
	megaMenuDynamicLinks?: MegaMenuDynamicLinks;
}

export function shouldKeepNavbarVisible(effectivePathname: string): boolean {
	return (
		effectivePathname === "/market" ||
		effectivePathname.startsWith("/market/") ||
		effectivePathname === "/products" ||
		effectivePathname === "/seller/pricing" ||
		effectivePathname === "/seller-guide" ||
		/^\/products\/[^/]+/.test(effectivePathname) ||
		/^\/sellers\/[^/]+\/products\/[^/]+/.test(effectivePathname)
	);
}

export default function RoleAwareNavbar({
	megaMenuDynamicLinks,
}: RoleAwareNavbarProps = {}) {
	const pathname = usePathname() ?? "";
	const { activeRole, hasSeller, status } = useAuth();
	const [mounted, setMounted] = React.useState(false);
	React.useEffect(() => {
		setMounted(true);
	}, []);
	React.useEffect(() => {
		markAppEntry();
	}, []);
	React.useEffect(() => {
		if (pathname) recordPathname(pathname);
	}, [pathname]);
	const authReady = status !== "unknown";
	const effectivePathname = pathname ?? "";

	const reservation = (
		<div className="root-nav-layout-reservation" aria-hidden="true" />
	);

	if (!effectivePathname) return reservation;
	if (isDelegatedWorkspacePath(effectivePathname)) return null;
	const isSellerOnboardingRoute = isStandaloneFlowPath(effectivePathname);
	const keepNavbarVisible = shouldKeepNavbarVisible(effectivePathname);
	const isAuthRoute =
		effectivePathname.startsWith("/login") ||
		effectivePathname.startsWith("/register");
	const isStorelessEarnings =
		effectivePathname === EARNINGS_PATH && authReady && !hasSeller;
	const isSellerWorkspaceRoute =
		effectivePathname.startsWith("/seller-center") && !isStorelessEarnings;
	if (isAuthRoute && authReady && status === "signedIn") return reservation;
	if ((isSellerOnboardingRoute || isSellerWorkspaceRoute) && !mounted) {
		return <div className="root-nav-layout-reservation" aria-hidden="true" />;
	}
	if (
		isSellerOnboardingRoute ||
		isSellerWorkspaceRoute ||
		(authReady && activeRole === "seller" && !isAuthRoute)
	) {
		return (
			<AutoHideNavShell
				autoHide={!keepNavbarVisible && !isSellerOnboardingRoute}
			>
				<SellerHeaderLoader onboarding={isSellerOnboardingRoute} />
			</AutoHideNavShell>
		);
	}

	return (
		<AutoHideNavShell autoHide={!keepNavbarVisible}>
			<LegacyNavbar megaMenuDynamicLinks={megaMenuDynamicLinks} />
		</AutoHideNavShell>
	);
}
