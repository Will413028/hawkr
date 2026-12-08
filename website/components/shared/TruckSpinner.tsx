"use client";

import { useEffect, useRef } from "react";
import AppIcon from "@/components/shared/AppIcon";
import { setInertOutside } from "@/lib/a11y/inert";
import { acquireBodyScrollLock } from "@/lib/browser/body-scroll-lock";
import { cn } from "@/lib/utils/cn";

interface TruckSpinnerProps {
	size?: number;
	label?: string;
	className?: string;
}

interface TruckMarkProps {
	size?: number;
	className?: string;
}

export function TruckMark({ size = 60, className }: TruckMarkProps) {
	return (
		<AppIcon
			name="truck"
			size={size}
			className={cn("animate-truck-bob motion-reduce:animate-none", className)}
			style={{
				color:
					"var(--truck-loading-vehicle-color, var(--color-brand-primary-strong))",
			}}
		/>
	);
}

export function TruckSpinner({
	size = 28,
	label = "載入中",
	className,
}: TruckSpinnerProps) {
	return (
		<span
			className={[
				"truck-loading__inline inline-flex items-center justify-center",
				className,
			]
				.filter(Boolean)
				.join(" ")}
			role="status"
			aria-label={label}
			style={{ width: size, height: size }}
		>
			<AppIcon
				name="truck"
				size={size}
				className="animate-truck-bob motion-reduce:animate-none"
			/>
		</span>
	);
}

interface TruckOverlayProps {
	message?: string;

	fullscreen?: boolean;
}

export function TruckOverlay({
	message = "處理中…",
	fullscreen = true,
}: TruckOverlayProps) {
	const hostRef = useRef<HTMLDivElement | null>(null);

	useEffect(() => {
		if (!fullscreen) return;
		const releaseScroll = acquireBodyScrollLock();
		const releaseInert = setInertOutside(hostRef.current);
		return () => {
			releaseInert();
			releaseScroll();
		};
	}, [fullscreen]);

	return (
		<div
			ref={hostRef}
			className={[
				"flex flex-col items-center justify-center gap-3 p-6 text-[var(--hkui-foreground)]",
				fullscreen
					? "fixed inset-0 z-[calc(var(--z-modal)+10)] bg-[var(--page-truck-scrim)] backdrop-blur-md"
					: "",
			]
				.filter(Boolean)
				.join(" ")}
			role="status"
			aria-live="polite"
		>
			<div className="relative w-[200px] h-20 bg-[var(--hkui-content1)] border border-[var(--hkui-divider)] rounded-[14px] overflow-hidden dark:bg-[var(--page-truck-panel-on-dark)] dark:border-[var(--page-truck-panel-border-on-dark)]">
				<span
					className="absolute bottom-2.5 left-1/2 -translate-x-1/2"
					aria-hidden="true"
				>
					<TruckMark />
				</span>
				<div
					className="truck-loading__road-line absolute right-0 bottom-1.5 left-0 h-1 animate-truck-road opacity-60 motion-reduce:animate-none"
					aria-hidden="true"
				/>
			</div>
			{message && (
				<p
					className={[
						"m-0 text-sm font-semibold rounded-full py-1.5 px-3.5 border",
						fullscreen
							? "text-[var(--page-truck-message-fg)] bg-[var(--page-truck-message-bg)] border-[var(--page-truck-message-border)]"
							: "text-[var(--hkui-foreground)] bg-[var(--hkui-content1)] border-[var(--hkui-divider)]",
					].join(" ")}
				>
					{message}
				</p>
			)}
		</div>
	);
}
