"use client";

import * as React from "react";
import { useAuth } from "@/lib/auth/context";
import { ACCESS_CLASSES, requiredAccessForPath } from "@/lib/auth/redirect";
import { getActiveRole } from "@/lib/auth/storage";
import { usePathname } from "@/lib/intl/navigation";
import { isDelegatedWorkspacePath } from "@/lib/navigation/delegated-workspace";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

const PUBLIC_ALLOWLIST = [
	"/privacy",
	"/terms",
	"/user-policy",
	"/return-policy",
	"/seller-terms",
	"/faq",
	"/seller-guide",
	"/about",
	"/contact",
	"/seller",
	"/login",
	"/register",
];

export default function SellerWorkspaceLock() {
	const router = useObservedRouter("seller_workspace_lock");
	const pathname = usePathname() ?? "";
	const { activeRole, status } = useAuth();
	const [redirecting, setRedirecting] = React.useState(false);

	React.useEffect(() => {
		if (status === "unknown") return;
		if (status !== "signedIn" || activeRole !== "seller") return;
		if (getActiveRole() !== "seller") return;
		if (!pathname) return;
		if (pathname.startsWith("/seller-center")) return;
		if (isDelegatedWorkspacePath(pathname)) return;
		const access = requiredAccessForPath(pathname);
		if (access && ACCESS_CLASSES[access].workspace === null) return;
		if (
			PUBLIC_ALLOWLIST.some(
				(p) => pathname === p || pathname.startsWith(`${p}/`),
			)
		)
			return;
		setRedirecting(true);
		router.replace("/seller-center/dashboard");
	}, [status, activeRole, pathname, router]);

	React.useEffect(() => {
		if (pathname.startsWith("/seller-center")) setRedirecting(false);
	}, [pathname]);

	return (
		<span className="visually-hidden" role="status" aria-live="polite">
			{redirecting ? "已為您切換到賣家工作區" : ""}
		</span>
	);
}
