import type * as React from "react";

export interface EmptyStateProps {
	children: React.ReactNode;
	className?: string;
}

export function EmptyState({
	children,
	className = "seller-empty",
}: EmptyStateProps) {
	return <div className={className}>{children}</div>;
}
