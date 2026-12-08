import type * as React from "react";

export function SectionHeader({
	step,
	title,
	desc,
	action,
}: {
	step?: number;
	title: string;
	desc: React.ReactNode;
	action?: React.ReactNode;
}) {
	return (
		<header className="flex items-start justify-between gap-3 flex-wrap">
			<div className="flex flex-col gap-1 min-w-0">
				<h2 className="text-lg font-bold m-0 tracking-tight text-hk-heading">
					{step ? `${step} · ${title}` : title}
				</h2>
				<p className="m-0 text-sm text-hk-muted leading-relaxed">{desc}</p>
			</div>
			{action}
		</header>
	);
}
