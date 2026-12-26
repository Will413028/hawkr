import type * as React from "react";

export interface StatCardProps {
	icon?: React.ReactNode;

	value: React.ReactNode;

	label: string;

	change?: React.ReactNode;

	changeNeutral?: boolean;

	caption?: string;

	note?: string;

	className?: string;
}

export function StatCard({
	icon,
	value,
	label,
	change,
	changeNeutral,
	caption,
	note,
	className = "seller-stat",
}: StatCardProps) {
	return (
		<div className={className}>
			{icon ? <div className="seller-stat__icon">{icon}</div> : null}
			<div className="seller-stat__value">{value}</div>
			<div className="seller-stat__label">{label}</div>
			{change !== undefined && change !== null && change !== "" ? (
				<div
					className={
						changeNeutral
							? "seller-stat__change seller-stat__change--neutral"
							: "seller-stat__change"
					}
				>
					{change}
				</div>
			) : null}
			{caption ? (
				<div className="truncate text-xs text-[var(--hkui-foreground-muted)]">
					{caption}
				</div>
			) : null}
			{note ? (
				<div className="text-xs text-[var(--hkui-foreground-muted)]">
					{note}
				</div>
			) : null}
		</div>
	);
}
