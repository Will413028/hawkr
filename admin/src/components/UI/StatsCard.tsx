import {
	MaterialSymbol,
	type MaterialSymbolName,
} from "@hawkr/icons/material-symbol";
import type React from "react";

export type StatCardVariant =
	| "store"
	| "warning"
	| "danger"
	| "success"
	| "trending";

export interface StatsCardProps {
	label: string;
	value: string | number;
	icon?: MaterialSymbolName;
	variant?: StatCardVariant;
	valueClassName?: string;
}

const StatsCard: React.FC<StatsCardProps> = ({
	label,
	value,
	icon,
	variant = "store",
	valueClassName,
}) => {
	const valueColorClass =
		variant === "warning" || variant === "danger" ? variant : "";

	return (
		<div className="stat-card-v2">
			<div className="stat-card-v2-content">
				<div className="stat-card-v2-label">{label}</div>
				<div
					className={`stat-card-v2-value ${valueColorClass} ${valueClassName || ""}`}
				>
					{value}
				</div>
			</div>
			<div className={`stat-card-v2-icon ${variant}`}>
				{icon ? (
					<MaterialSymbol name={icon} size={20} />
				) : (
					<span className="stat-card-v2-icon-placeholder" />
				)}
			</div>
		</div>
	);
};

export default StatsCard;
