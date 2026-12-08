import type * as React from "react";

export type SummaryStatTint = "primary" | "accent" | "info" | "secondary";

export function nextSummaryTabIndex(
	key: string,
	currentIndex: number,
	tabCount: number,
): number | null {
	if (tabCount <= 0 || currentIndex < 0 || currentIndex >= tabCount)
		return null;

	switch (key) {
		case "ArrowRight":
			return (currentIndex + 1) % tabCount;
		case "ArrowLeft":
			return (currentIndex - 1 + tabCount) % tabCount;
		case "Home":
			return 0;
		case "End":
			return tabCount - 1;
		default:
			return null;
	}
}

export function SummaryStatCard({
	label,
	value,
	tint,
	icon,
	active,
	onClick,
	tabIndex,
}: {
	label: string;
	value?: string;
	tint: SummaryStatTint;
	icon: React.ReactNode;
	active?: boolean;
	onClick?: () => void;
	tabIndex?: 0 | -1;
}) {
	const className = [
		"seller-inventory__stat",
		onClick ? "is-clickable" : "",
		active ? "is-active" : "",
	]
		.filter(Boolean)
		.join(" ");

	const inner = (
		<>
			<span className={`seller-inventory__stat-icon is-${tint}`}>{icon}</span>

			<strong>{value || " "}</strong>
			<small>{label}</small>
		</>
	);

	if (onClick) {
		return (
			<button
				type="button"
				className={className}
				role="tab"
				aria-selected={active}
				tabIndex={tabIndex}
				onClick={onClick}
			>
				{inner}
			</button>
		);
	}

	return <div className={className}>{inner}</div>;
}
