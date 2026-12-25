"use client";

import { useTranslations } from "next-intl";
import { useId, useSyncExternalStore } from "react";
import { FOOTER_ICON_LINK } from "@/components/shared/footerChrome";
import {
	getServerSiteBackgroundState,
	getSiteBackgroundState,
	subscribeSiteBackground,
	toggleSiteBackgroundPaused,
} from "@/lib/animation/site-background-state";
import { cn } from "@/lib/utils/cn";

export default function SiteBackgroundToggle({
	variant = "footer",
}: {
	variant?: "footer" | "page" | "icon";
}) {
	const { available, paused } = useSyncExternalStore(
		subscribeSiteBackground,
		getSiteBackgroundState,
		getServerSiteBackgroundState,
	);
	const te = useTranslations("errors.shell");
	const hintId = `${useId()}-site-background-hint`;
	const label = !available ? "靜態背景" : paused ? "播放背景" : "暫停背景";
	return (
		<div
			className={cn(
				variant === "icon" ? "contents" : "site-background-control",
				variant === "page" && "site-background-control--page",
			)}
		>
			<button
				type="button"
				className={
					variant === "icon"
						? FOOTER_ICON_LINK
						: "site-background-control__button min-h-11 px-3"
				}
				disabled={!available}
				aria-describedby={available ? undefined : hintId}
				title={
					available
						? variant === "icon"
							? label
							: undefined
						: te("backgroundUnsupported")
				}
				aria-pressed={available ? paused : undefined}
				onClick={toggleSiteBackgroundPaused}
			>
				{variant === "icon" && (
					<svg
						width="20"
						height="20"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						strokeWidth="1.8"
						strokeLinecap="round"
						strokeLinejoin="round"
						aria-hidden="true"
					>
						{paused || !available ? (
							<path d="m9 5 10 7-10 7V5Z" />
						) : (
							<path d="M9 5v14M15 5v14" />
						)}
					</svg>
				)}
				<span className={variant === "icon" ? "sr-only" : undefined}>
					{label}
				</span>
			</button>
			{available ? null : (
				<span id={hintId} className="sr-only">
					{te("backgroundUnsupported")}
				</span>
			)}
		</div>
	);
}
