"use client";

import Button from "@/components/ui/Button";
import type { InvoiceTaxStatusBanner } from "../invoiceTaxStatusBanner";
import { DeadlineCountdown } from "./DeadlineCountdown";

interface Props {
	banner: InvoiceTaxStatusBanner;

	deadlineAt?: string;

	selfIssueEffective?: boolean;

	notes?: readonly string[];
	className?: string;
}

const TONE_CLASS: Record<InvoiceTaxStatusBanner["tone"], string> = {
	neutral: "border-divider bg-content2 text-[var(--hkui-foreground)]",
	info: "border-[var(--hkui-info-200)] bg-info-50 text-info-700",
	success: "border-[var(--hkui-success-200)] bg-success-50 text-success-700",
	warning: "border-[var(--hkui-warning-200)] bg-warning-50 text-warning-700",
	danger: "border-[var(--hkui-danger-200)] bg-danger-50 text-danger-700",
};

export function TaxStatusCard({
	banner,
	deadlineAt,
	selfIssueEffective,
	notes,
	className,
}: Props) {
	return (
		<section
			role={banner.tone === "danger" ? "alert" : "status"}
			className={[
				"flex flex-col gap-[var(--hkui-space-2)] rounded-hkui-lg border p-[var(--hkui-space-4)]",
				TONE_CLASS[banner.tone],
				className,
			]
				.filter(Boolean)
				.join(" ")}
		>
			<div className="flex flex-wrap items-center gap-[var(--hkui-space-2)]">
				<strong className="text-base font-bold">{banner.title}</strong>
				{selfIssueEffective ? (
					<span className="rounded-full bg-warning-50 px-2 py-[3px] text-[0.6875rem] font-black text-warning-700">
						自行開票責任生效中
					</span>
				) : null}
				{banner.showDeadline && deadlineAt ? (
					<DeadlineCountdown deadlineAt={deadlineAt} />
				) : null}
			</div>

			<p className="m-0 text-[0.8125rem] leading-relaxed text-[var(--hkui-foreground-soft)]">
				{banner.description}
			</p>

			{notes && notes.length > 0 ? (
				<ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[0.8125rem] leading-relaxed text-[var(--hkui-foreground-soft)]">
					{notes.map((note) => (
						<li key={note}>{note}</li>
					))}
				</ul>
			) : null}

			{banner.ctaLabel && banner.ctaHref ? (
				<div className="mt-1">
					<Button size="lg" variant="bordered" href={banner.ctaHref}>
						{banner.ctaLabel}
					</Button>
				</div>
			) : null}
		</section>
	);
}

export default TaxStatusCard;
