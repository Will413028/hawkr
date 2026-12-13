import type * as React from "react";

const CARD =
	"bg-hk-surface-card border border-hk-border-soft rounded-[24px] p-6 flex flex-col gap-4 scroll-mt-5 dark:bg-white/4 dark:border-[#f5dea5]/14";

export default function SectionCard({
	id,
	title,
	description,
	children,
}: {
	id: string;
	title: string;
	description: React.ReactNode;
	children: React.ReactNode;
}) {
	return (
		<section className={CARD} id={id}>
			<header className="flex flex-col gap-1 min-w-0">
				<h2 className="text-lg font-bold m-0 tracking-tight text-hk-heading">
					{title}
				</h2>
				<p className="m-0 text-sm text-hk-muted leading-relaxed">
					{description}
				</p>
			</header>
			{children}
		</section>
	);
}
