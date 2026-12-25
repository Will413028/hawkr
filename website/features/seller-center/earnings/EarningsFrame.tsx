"use client";

import type * as React from "react";
import RouteLoadingSkeleton from "@/components/shared/RouteLoadingSkeleton";
import { useSellerIdentity } from "@/components/shared/useSellerIdentity";
import SellerCenterShell from "@/features/seller-center/components/SellerCenterShell";
import { useZoneIdentity } from "@/lib/auth/zone-identity";

export default function EarningsFrame({
	children,
}: {
	children: React.ReactNode;
}) {
	const { isSeller } = useZoneIdentity();
	return isSeller ? (
		<SellerFrame>{children}</SellerFrame>
	) : (
		<PlainFrame>{children}</PlainFrame>
	);
}

function SellerFrame({ children }: { children: React.ReactNode }) {
	const { loading, setupIncomplete } = useSellerIdentity();
	if (loading) return <RouteLoadingSkeleton page variant="workspace" />;
	if (setupIncomplete) return <PlainFrame>{children}</PlainFrame>;
	return <SellerCenterShell>{children}</SellerCenterShell>;
}

function PlainFrame({ children }: { children: React.ReactNode }) {
	return (
		<div className="mx-auto w-full max-w-[960px] px-[var(--hkui-space-4)] py-[var(--hkui-space-6)]">
			{children}
		</div>
	);
}
