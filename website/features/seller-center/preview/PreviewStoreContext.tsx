"use client";

import * as React from "react";
import type { PublicStoreView } from "@/lib/seller/public-store";

interface PreviewStoreValue {
	view: PublicStoreView;

	canBePublic: boolean;
}

const PreviewStoreContext = React.createContext<PreviewStoreValue | null>(null);

export const PreviewStoreProvider = PreviewStoreContext.Provider;

export function usePreviewStore(): PreviewStoreValue {
	const value = React.useContext(PreviewStoreContext);
	if (!value) throw new Error("usePreviewStore outside the storefront preview");
	return value;
}

export function PreviewPublicOnly({
	unavailable,
	children,
}: {
	unavailable: string;
	children: React.ReactNode;
}) {
	const { canBePublic } = usePreviewStore();
	if (canBePublic) return <>{children}</>;
	return (
		<div
			className="glass-card glass-card--lg"
			style={{ marginTop: 24, textAlign: "center", color: "var(--ink-body)" }}
			data-storefront-preview-unavailable="true"
		>
			<p>{unavailable}</p>
		</div>
	);
}
