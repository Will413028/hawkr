import {
	MaterialSymbol,
	type MaterialSymbolName,
} from "@hawkr/icons/material-symbol";
import type React from "react";
import { onActivateKey } from "@/lib/a11y";

export type StatCardVariant = "success" | "warning" | "danger" | "default";

export interface StatCardProps {
	label: string;
	value: string | number;
	icon?: MaterialSymbolName;
	variant?: StatCardVariant;
	prefix?: string;
	onClick?: () => void;

	valueAction?: React.ReactNode;
}

const StatCard: React.FC<StatCardProps> = ({
	label,
	value,
	icon,
	variant = "default",
	prefix,
	onClick,
	valueAction,
}) => {
	const valueColorClass =
		variant === "warning" ? "warning" : variant === "danger" ? "danger" : "";

	const iconVariant = variant === "default" ? "success" : variant;

	const displayValue = prefix
		? `${prefix} ${typeof value === "number" ? value.toLocaleString() : value}`
		: typeof value === "number"
			? value.toLocaleString()
			: value;

	const interactiveProps = onClick
		? {
				role: "button" as const,
				tabIndex: 0,
				onClick,
				onKeyDown: onActivateKey(onClick),
			}
		: {};

	return (
		<div
			className={`stat-card ${onClick ? "clickable" : ""}`}
			{...interactiveProps}
		>
			<div className="stat-content">
				<div className="stat-label">{label}</div>
				<div className={`stat-value ${valueColorClass}`}>
					{displayValue}
					{valueAction}
				</div>
			</div>
			<div className="stat-icon">
				<div className={`stat-icon-inner ${iconVariant}`}>
					{icon ? <MaterialSymbol name={icon} /> : null}
				</div>
			</div>
		</div>
	);
};

export default StatCard;
