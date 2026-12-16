"use client";

import * as React from "react";
import { usePathname } from "@/lib/intl/navigation";

interface Options {
	disabled?: boolean;

	topThreshold?: number;

	directionDelta?: number;

	revealZone?: number;

	minVisibleMs?: number;

	revealEdge?: "top" | "bottom" | "none";
}

interface UseAutoHideNavResult {
	hidden: boolean;

	pin: () => () => void;
}

const ROUTE_SETTLE_MS = 900;

export function useAutoHideNav(opts: Options = {}): UseAutoHideNavResult {
	const disabled = opts.disabled ?? false;
	const topThreshold = opts.topThreshold ?? 80;
	const directionDelta = opts.directionDelta ?? 6;
	const revealZone = opts.revealZone ?? 64;
	const minVisibleMs = opts.minVisibleMs ?? 220;
	const revealEdge = opts.revealEdge ?? "top";

	const [hidden, setHidden] = React.useState(false);
	const pinCount = React.useRef(0);
	const lastY = React.useRef(0);
	const lastShowAt = React.useRef(0);
	const ticking = React.useRef(false);
	const routeSettleUntil = React.useRef(0);

	const pin = React.useCallback(() => {
		pinCount.current += 1;
		setHidden(false);
		return () => {
			pinCount.current = Math.max(0, pinCount.current - 1);
		};
	}, []);

	const pathname = usePathname() ?? "";
	// biome-ignore lint/correctness/useExhaustiveDependencies: re-baseline on route change
	React.useEffect(() => {
		if (disabled) return;
		routeSettleUntil.current = Date.now() + ROUTE_SETTLE_MS;
		lastY.current = window.scrollY || 0;
		lastShowAt.current = Date.now();
		setHidden(false);
	}, [pathname, disabled]);

	React.useEffect(() => {
		if (disabled) {
			setHidden(false);
			return;
		}

		if (
			typeof window === "undefined" ||
			window.matchMedia?.("(prefers-reduced-motion: reduce)").matches
		) {
			return;
		}

		lastY.current = window.scrollY || 0;
		const overlayOpen = () =>
			document.body.hasAttribute("data-hk-overlay-open");

		const evaluate = () => {
			ticking.current = false;
			if (overlayOpen()) return;
			const y = window.scrollY || 0;
			const delta = y - lastY.current;
			lastY.current = y;

			if (pinCount.current > 0) {
				setHidden(false);
				lastShowAt.current = Date.now();
				return;
			}
			if (y < topThreshold) {
				setHidden(false);
				lastShowAt.current = Date.now();
				return;
			}
			if (delta > directionDelta) {
				if (Date.now() < routeSettleUntil.current) return;
				if (Date.now() - lastShowAt.current >= minVisibleMs) {
					setHidden(true);
				}
			} else if (delta < -directionDelta) {
				setHidden(false);
				lastShowAt.current = Date.now();
			}
		};

		const onScroll = () => {
			if (overlayOpen()) return;
			if (ticking.current) return;
			ticking.current = true;
			window.requestAnimationFrame(evaluate);
		};

		const onOverlayAttrChange = () => {
			if (overlayOpen()) {
				setHidden(false);
				lastShowAt.current = Date.now();
			} else {
				lastY.current = window.scrollY || 0;
				evaluate();
			}
		};
		const overlayObserver = new MutationObserver(onOverlayAttrChange);
		overlayObserver.observe(document.body, {
			attributes: true,
			attributeFilter: ["data-hk-overlay-open"],
		});

		const inRevealZone = (clientY: number) => {
			if (revealEdge === "none") return false;
			if (revealEdge === "bottom") {
				return clientY >= window.innerHeight - revealZone;
			}
			return clientY <= revealZone;
		};
		const onMouseMove = (e: MouseEvent) => {
			if (overlayOpen()) return;
			if (inRevealZone(e.clientY)) {
				lastShowAt.current = Date.now();
				setHidden(false);
			}
		};
		const onPointerMove = (e: PointerEvent) => {
			if (overlayOpen()) return;
			if (e.pointerType !== "mouse" && e.pointerType !== "pen") return;
			if (inRevealZone(e.clientY)) {
				lastShowAt.current = Date.now();
				setHidden(false);
			}
		};
		const onMouseEnter = (e: MouseEvent) => {
			if (overlayOpen()) return;
			if (inRevealZone(e.clientY)) setHidden(false);
		};

		const bottomGestureBand = Math.max(revealZone, 72);
		const swipeRevealDistance = 24;
		let touchStartY: number | null = null;
		const onTouchStart = (e: TouchEvent) => {
			if (overlayOpen()) return;
			if (revealEdge !== "bottom") return;
			const t = e.touches[0];
			touchStartY =
				t && t.clientY >= window.innerHeight - bottomGestureBand
					? t.clientY
					: null;
		};
		const onTouchMove = (e: TouchEvent) => {
			if (overlayOpen()) return;
			if (revealEdge !== "bottom" || touchStartY === null) return;
			const t = e.touches[0];
			if (!t) return;
			if (touchStartY - t.clientY > swipeRevealDistance) {
				lastShowAt.current = Date.now();
				setHidden(false);
				touchStartY = null;
			}
		};
		const onTouchEnd = () => {
			touchStartY = null;
		};

		const onProgrammaticScroll = () => {
			lastY.current = window.scrollY || 0;
		};
		window.addEventListener("hk:programmatic-scroll", onProgrammaticScroll);

		window.addEventListener("scroll", onScroll, { passive: true });
		window.addEventListener("mousemove", onMouseMove, { passive: true });
		window.addEventListener("pointermove", onPointerMove, { passive: true });
		document.addEventListener("mouseenter", onMouseEnter, { passive: true });
		if (revealEdge === "bottom") {
			window.addEventListener("touchstart", onTouchStart, { passive: true });
			window.addEventListener("touchmove", onTouchMove, { passive: true });
			window.addEventListener("touchend", onTouchEnd, { passive: true });
		}
		return () => {
			overlayObserver.disconnect();
			window.removeEventListener(
				"hk:programmatic-scroll",
				onProgrammaticScroll,
			);
			window.removeEventListener("scroll", onScroll);
			window.removeEventListener("mousemove", onMouseMove);
			window.removeEventListener("pointermove", onPointerMove);
			document.removeEventListener("mouseenter", onMouseEnter);
			window.removeEventListener("touchstart", onTouchStart);
			window.removeEventListener("touchmove", onTouchMove);
			window.removeEventListener("touchend", onTouchEnd);
		};
	}, [
		disabled,
		topThreshold,
		directionDelta,
		revealZone,
		minVisibleMs,
		revealEdge,
	]);

	return { hidden, pin };
}
