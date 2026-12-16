"use client";

import * as React from "react";
import { usePrefersReducedMotion } from "@/lib/a11y/reduced-motion";

export interface CarouselAutoplayOptions {
	count: number;

	intervalMs: number;

	enabled?: boolean;

	paused?: boolean;

	onTick: () => void;
}

export interface CarouselAutoplay<T extends HTMLElement = HTMLElement> {
	containerRef: React.RefCallback<T>;

	running: boolean;
}

export function useCarouselAutoplay<T extends HTMLElement = HTMLElement>({
	count,
	intervalMs,
	enabled = true,
	paused = false,
	onTick,
}: CarouselAutoplayOptions): CarouselAutoplay<T> {
	const [node, setNode] = React.useState<T | null>(null);
	const [held, setHeld] = React.useState(false);
	const [documentHidden, setDocumentHidden] = React.useState(false);
	const reducedMotion = usePrefersReducedMotion();

	const onTickRef = React.useRef(onTick);
	React.useLayoutEffect(() => {
		onTickRef.current = onTick;
	}, [onTick]);

	React.useEffect(() => {
		if (!node) return;
		const hold = () => setHeld(true);
		const release = () => setHeld(false);
		node.addEventListener("pointerenter", hold);
		node.addEventListener("pointerleave", release);
		node.addEventListener("focusin", hold);
		node.addEventListener("focusout", release);
		return () => {
			node.removeEventListener("pointerenter", hold);
			node.removeEventListener("pointerleave", release);
			node.removeEventListener("focusin", hold);
			node.removeEventListener("focusout", release);
		};
	}, [node]);

	React.useEffect(() => {
		const sync = () => setDocumentHidden(document.hidden);
		sync();
		document.addEventListener("visibilitychange", sync);
		return () => document.removeEventListener("visibilitychange", sync);
	}, []);

	const running =
		enabled &&
		!paused &&
		!held &&
		!documentHidden &&
		!reducedMotion &&
		count > 1 &&
		intervalMs > 0;

	React.useEffect(() => {
		if (!running) return;
		const id = window.setInterval(() => onTickRef.current(), intervalMs);
		return () => window.clearInterval(id);
	}, [running, intervalMs]);

	return { containerRef: setNode, running };
}
