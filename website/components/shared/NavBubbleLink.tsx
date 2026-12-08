"use client";

import * as React from "react";
import Link from "@/components/shared/Link";
import {
	NOTIF_BELL_BADGE,
	NOTIF_BELL_INNER,
} from "@/components/shared/notifBell";
import { cn } from "@/lib/utils/cn";

export interface NavBubbleLinkProps {
	href: string;
	className?: string;

	label: string;
	count: number;

	countLabel: (display: string) => string;
	children?: React.ReactNode;
	onClick?: React.MouseEventHandler<HTMLAnchorElement>;
	onFocus?: React.FocusEventHandler<HTMLAnchorElement>;
	onMouseEnter?: React.MouseEventHandler<HTMLAnchorElement>;
	onPointerDown?: React.PointerEventHandler<HTMLAnchorElement>;

	innerProps?: Record<string, string>;
	badgeProps?: Record<string, string>;

	prefetchOnIntent?: boolean;
}

export default function NavBubbleLink({
	href,
	className,
	label,
	count,
	countLabel,
	children,
	onClick,
	onFocus,
	onMouseEnter,
	onPointerDown,
	innerProps,
	badgeProps,
	prefetchOnIntent = false,
}: NavBubbleLinkProps) {
	const [routePrefetchEnabled, setRoutePrefetchEnabled] = React.useState(false);
	const display = count > 99 ? "99+" : String(count);
	const hasCount = count > 0;
	const accessibleName = hasCount ? `${label} ${countLabel(display)}` : label;

	const [liveMessage, setLiveMessage] = React.useState("");
	const previousCount = React.useRef(count);
	React.useEffect(() => {
		if (previousCount.current === count) return;
		previousCount.current = count;
		setLiveMessage(count > 0 ? `${label} ${countLabel(display)}` : "");
	}, [count, display, label, countLabel]);

	const armPrefetch = React.useCallback(() => {
		if (!prefetchOnIntent) return;
		setRoutePrefetchEnabled(true);
	}, [prefetchOnIntent]);

	return (
		<>
			<Link
				href={href}
				prefetch={
					prefetchOnIntent ? (routePrefetchEnabled ? null : false) : undefined
				}
				className={cn(
					"notif-bell relative min-h-11 min-w-11",
					hasCount && "notif-bell--has-unread",
					className,
				)}
				data-has-unread={hasCount ? "true" : undefined}
				onClick={onClick}
				onFocus={(event) => {
					armPrefetch();
					onFocus?.(event);
				}}
				onMouseEnter={(event) => {
					armPrefetch();
					onMouseEnter?.(event);
				}}
				onPointerDown={(event) => {
					armPrefetch();
					onPointerDown?.(event);
				}}
			>
				<small className="sr-only" data-nav-bubble-name="">
					{accessibleName}
				</small>
				<span {...innerProps} className={NOTIF_BELL_INNER}>
					{children}
				</span>
				{hasCount && (
					<span {...badgeProps} className={NOTIF_BELL_BADGE} aria-hidden="true">
						{display}
					</span>
				)}
			</Link>

			<span className="sr-only" aria-live="polite" data-nav-bubble-live="">
				{liveMessage}
			</span>
		</>
	);
}
