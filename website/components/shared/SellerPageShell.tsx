import type * as React from "react";
import { cn } from "@/lib/utils/cn";

interface SellerPageShellProps {
	title: React.ReactNode;

	eyebrow?: React.ReactNode;

	subtitle?: React.ReactNode;

	actions?: React.ReactNode;

	actionsClassName?: string;

	toolbar?: React.ReactNode;

	className?: string;
	children?: React.ReactNode;
}

export function SellerPageShell({
	title,
	eyebrow,
	subtitle,
	actions,
	actionsClassName,
	toolbar,
	className,
	children,
}: SellerPageShellProps) {
	return (
		<div className={cn("flex flex-col gap-[var(--hkui-space-6)]", className)}>
			<header className="flex justify-between items-end gap-[var(--hkui-space-4)] flex-wrap m-0">
				<div className="flex flex-col gap-1 min-w-0">
					{eyebrow ? (
						<small className="text-[length:var(--hkui-text-tiny)] font-bold tracking-[0.12em] uppercase text-[var(--hkui-foreground-muted)]">
							{eyebrow}
						</small>
					) : null}
					<h1 className="font-[var(--hkui-font-display)] text-[1.75rem] font-bold leading-[1.2] tracking-[var(--hkui-tracking-tight)] text-[var(--hkui-foreground)] m-0">
						{title}
					</h1>
					{subtitle ? (
						<p className="m-0 text-[0.8125rem] leading-[1.5] text-[var(--hkui-foreground-soft)]">
							{subtitle}
						</p>
					) : null}
				</div>
				{actions ? (
					<div
						className={cn(
							"seller-page-shell__actions flex items-center gap-[var(--hkui-space-3)] flex-wrap",
							actionsClassName,
						)}
					>
						{actions}
					</div>
				) : null}
			</header>
			{toolbar}
			{children}
		</div>
	);
}

export default SellerPageShell;
