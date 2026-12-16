"use client";

import * as React from "react";
import { cn } from "@/lib/utils/cn";

export interface CarouselDotsProps {
	count: number;

	active: number;
	onSelect: (index: number) => void;

	label: string;

	dotLabel: (index: number) => string;

	controls: string;

	dotKey?: (index: number) => React.Key;
	className?: string;
}

export default function CarouselDots({
	count,
	active,
	onSelect,
	label,
	dotLabel,
	controls,
	dotKey,
	className,
}: CarouselDotsProps) {
	const listRef = React.useRef<HTMLDivElement | null>(null);

	const focusDot = (index: number) => {
		const next = ((index % count) + count) % count;
		onSelect(next);
		listRef.current
			?.querySelectorAll<HTMLButtonElement>('[role="tab"]')
			.item(next)
			?.focus();
	};

	const onKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
		if (event.key === "ArrowRight" || event.key === "ArrowDown") {
			event.preventDefault();
			focusDot(active + 1);
		} else if (event.key === "ArrowLeft" || event.key === "ArrowUp") {
			event.preventDefault();
			focusDot(active - 1);
		} else if (event.key === "Home") {
			event.preventDefault();
			focusDot(0);
		} else if (event.key === "End") {
			event.preventDefault();
			focusDot(count - 1);
		}
	};

	if (count < 2) return null;

	return (
		<div
			ref={listRef}
			role="tablist"
			aria-label={label}
			className={cn("flex justify-center gap-2 self-center", className)}
			onKeyDown={onKeyDown}
		>
			{Array.from({ length: count }, (_, index) => (
				<button
					key={dotKey ? dotKey(index) : index}
					type="button"
					role="tab"
					aria-selected={index === active}
					aria-controls={controls}
					aria-label={dotLabel(index)}
					tabIndex={index === active ? 0 : -1}
					data-active={index === active}
					className={cn(
						"relative h-1.5 cursor-pointer rounded-full border-0 p-0",
						"transition-colors duration-[220ms] ease-[var(--hkui-ease)] motion-reduce:transition-none",
						"before:absolute before:-inset-[19px] before:content-['']",
						"focus-visible:!outline-none focus-visible:![box-shadow:var(--hkui-focus-ring)]",
						index === active
							? "w-5 bg-[var(--page-accent-marker)]"
							: "w-1.5 bg-[var(--page-carousel-dot-idle)] hover:bg-[var(--page-carousel-dot-hover)]",
					)}
					onClick={() => onSelect(index)}
				/>
			))}
		</div>
	);
}
