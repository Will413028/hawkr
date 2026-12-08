"use client";

import * as React from "react";
import {
	TEXT_SCALE_LABELS,
	TEXT_SCALES,
	useTextScale,
} from "@/lib/theme/text-scale";
import { cn } from "@/lib/utils/cn";

export default function TextScaleControl({
	className = "",
}: {
	className?: string;
}) {
	const { scale, setScale } = useTextScale();
	const groupName = `${React.useId()}-text-scale`;

	return (
		<div
			role="radiogroup"
			aria-label="字體大小"
			className={cn(
				"relative inline-flex items-center",
				"bg-hk-surface-muted p-1 rounded-hk-md gap-1.5",
				className,
			)}
		>
			{TEXT_SCALES.map((option) => {
				const selected = option === scale;
				return (
					<label
						key={option}
						data-selected={selected}
						className={cn(
							"relative inline-flex items-center justify-center gap-2 cursor-pointer font-medium text-hk-muted transition-colors duration-200 motion-reduce:transition-none",
							"h-11 min-w-11 px-4 text-sm rounded-hk-md",

							"has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-[-2px] has-[:focus-visible]:outline-[var(--hkui-focus)]",
							"data-[selected=true]:bg-hk-surface-elevated data-[selected=true]:text-hk-heading data-[selected=true]:shadow-hk-sm",
						)}
					>
						<input
							type="radio"
							name={groupName}
							value={option}
							checked={selected}
							onChange={() => setScale(option)}
							className="sr-only"
						/>
						{TEXT_SCALE_LABELS[option]}
					</label>
				);
			})}
		</div>
	);
}
