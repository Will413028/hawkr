"use client";

import * as React from "react";
import { useAuth } from "@/lib/auth/context";
import { getActiveRole } from "@/lib/auth/storage";
import { usePathname } from "@/lib/intl/navigation";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

const BUYER_ONLY_WITHOUT_ZONE_GATE = ["/cart", "/orders", "/payment"];

export default function SellerWorkspaceLock() {
	const router = useObservedRouter("seller_workspace_lock");
	const pathname = usePathname() ?? "";
	const { activeRole, status } = useAuth();
	const [redirecting, setRedirecting] = React.useState(false);

	React.useEffect(() => {
		if (status !== "signedIn" || activeRole !== "seller") return;
		if (getActiveRole() !== "seller") return;
		if (
			!BUYER_ONLY_WITHOUT_ZONE_GATE.some(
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
