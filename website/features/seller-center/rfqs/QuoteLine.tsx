import type * as React from "react";

export default function QuoteLine({
	label,
	children,
}: {
	label: string;
	children: React.ReactNode;
}) {
	return (
		<div className="grid grid-cols-[8rem_1fr] gap-2">
			<dt className="text-hk-muted">{label}</dt>
			<dd className="m-0 min-w-0 whitespace-pre-wrap break-words">
				{children}
			</dd>
		</div>
	);
}
