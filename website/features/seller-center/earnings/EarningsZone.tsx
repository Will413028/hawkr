import * as React from "react";
import RouteLoadingSkeleton from "@/components/shared/RouteLoadingSkeleton";
import ZoneGate from "@/components/shared/ZoneGate";
import { requireZone } from "@/lib/auth/require-zone";
import EarningsFrame from "./EarningsFrame";

export default function EarningsZone({
	children,
}: {
	children: React.ReactNode;
}) {
	return (
		<React.Suspense
			fallback={<RouteLoadingSkeleton page variant="workspace" />}
		>
			<EarningsGate>{children}</EarningsGate>
		</React.Suspense>
	);
}

async function EarningsGate({ children }: { children: React.ReactNode }) {
	const zone = await requireZone("account");
	const required =
		zone.kind === "allow" && zone.identity.isSeller ? "seller" : "account";
	return (
		<ZoneGate required={required}>
			<EarningsFrame>{children}</EarningsFrame>
		</ZoneGate>
	);
}
