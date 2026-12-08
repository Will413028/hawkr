import type * as React from "react";
import { foldOrderInvoiceState } from "@/lib/invoices/orderInvoiceState";

const TONE_CLASS = {
	info: "border-info-200 bg-info-50 text-info-700",
	warning: "border-warning-200 bg-warning-50 text-warning-700",
	danger: "border-danger-200 bg-danger-50 text-danger-700",
} as const;

interface InvoiceStateBannerProps {
	state: string;

	notice: string;

	onRefresh?: () => void;

	actions?: React.ReactNode;
}

export function InvoiceStateBanner({
	state,
	notice,
	onRefresh,
	actions,
}: InvoiceStateBannerProps) {
	const banner = foldOrderInvoiceState(state);
	if (!banner) return null;
	return (
		<section
			className={`rounded-hkui-md border p-4 text-sm ${TONE_CLASS[banner.tone]}`}
			role={banner.role}
		>
			<strong className="block text-base">{banner.title}</strong>
			{notice ? <p className="m-0 mt-1 leading-relaxed">{notice}</p> : null}
			{banner.showRefresh && onRefresh ? (
				<button
					type="button"
					className="mt-2 inline-flex min-h-[44px] items-center bg-transparent p-0 text-sm font-semibold underline underline-offset-2"
					onClick={onRefresh}
				>
					重新整理
				</button>
			) : null}
			{actions ? (
				<div className="mt-3 flex flex-wrap gap-2">{actions}</div>
			) : null}
		</section>
	);
}
