"use client";

import { MaterialSymbol } from "@hawkr/icons/material-symbol";

export type InvoiceBannerTone = "success" | "warning" | "danger";

export interface InvoiceBanner {
	tone: InvoiceBannerTone;
	text: string;
}

export default function InvoiceResultBanner({
	banner,
}: {
	banner: InvoiceBanner | null;
}) {
	if (!banner) return null;
	if (banner.tone === "danger") {
		return (
			<div className="invoice-danger-notice" role="alert">
				<MaterialSymbol name="error" />
				<div>{banner.text}</div>
			</div>
		);
	}
	if (banner.tone === "warning") {
		return (
			<div className="invoice-page-notice" role="status" aria-live="polite">
				<MaterialSymbol name="info" />
				<div>{banner.text}</div>
			</div>
		);
	}
	return (
		<div className="invoice-success-notice" role="status" aria-live="polite">
			<MaterialSymbol name="check_circle" />
			<div>{banner.text}</div>
		</div>
	);
}
