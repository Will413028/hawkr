"use client";

import * as React from "react";
import LegacyFooter from "@/components/shared/Footer";
import SellerFooter from "@/components/shared/SellerFooter";
import SiteBackgroundToggle from "@/components/shared/SiteBackgroundToggle";
import { useAuth } from "@/lib/auth/context";
import { usePathname } from "@/lib/intl/navigation";
import { isDelegatedWorkspacePath } from "@/lib/navigation/delegated-workspace";
import { footerPerspectiveForPathname } from "@/lib/navigation/footer-perspective";
import { isStandaloneFlowPath } from "@/lib/navigation/standalone-flow";
import { isStorelessEarnings } from "@/lib/seller/earnings-path";

const FOOTER_RESERVE = "min-h-[var(--footer-reserve,560px)]";

export default function RoleAwareFooter({
	categoryColumns,
}: {
	categoryColumns: React.ReactNode;
}) {
	const pathname = usePathname() ?? "";
	const { activeRole, hasSeller, status } = useAuth();
	const [mounted, setMounted] = React.useState(false);
	React.useEffect(() => setMounted(true), []);
	if (isStandaloneFlowPath(pathname) || isDelegatedWorkspacePath(pathname)) {
		return (
			<footer className="site-background-footer">
				<SiteBackgroundToggle variant="page" />
			</footer>
		);
	}
	if (!mounted || status === "unknown" || !pathname) {
		return (
			<div
				className={`${FOOTER_RESERVE} w-full bg-[var(--brand-text-black)]`}
				aria-hidden="true"
			/>
		);
	}
	if (
		!isStorelessEarnings(pathname, status, hasSeller) &&
		footerPerspectiveForPathname(pathname, activeRole) === "seller"
	) {
		return <SellerFooter />;
	}
	return <LegacyFooter categoryColumns={categoryColumns} />;
}
