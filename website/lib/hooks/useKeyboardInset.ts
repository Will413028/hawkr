"use client";

import * as React from "react";

function isEditableTarget(): boolean {
	const el = document.activeElement;
	if (!el) return false;
	const tag = el.tagName;
	return (
		tag === "TEXTAREA" ||
		tag === "INPUT" ||
		(el as HTMLElement).isContentEditable
	);
}

export function useKeyboardInset(): void {
	React.useEffect(() => {
		const vv =
			typeof window !== "undefined" ? window.visualViewport : undefined;
		if (!vv) return;

		const root = document.documentElement;
		const OPEN_THRESHOLD = 80;
		let raf = 0;
		let wasOpen = false;
		let settleTimers: ReturnType<typeof setTimeout>[] = [];

		const apply = () => {
			raf = 0;
			const measured = Math.max(
				0,
				window.innerHeight - vv.height - vv.offsetTop,
			);
			const inset = isEditableTarget() ? measured : 0;
			const open = inset >= OPEN_THRESHOLD;
			root.style.setProperty("--keyboard-inset", open ? `${inset}px` : "0px");
			if (open) {
				root.setAttribute("data-keyboard-open", "");
				if (!wasOpen) window.scrollTo(0, 0);
			} else {
				root.removeAttribute("data-keyboard-open");
			}
			wasOpen = open;
		};

		const schedule = () => {
			if (raf) return;
			raf = window.requestAnimationFrame(apply);
		};

		const settle = () => {
			settleTimers.forEach(clearTimeout);
			settleTimers = [120, 300, 600].map((d) => setTimeout(schedule, d));
		};

		apply();
		vv.addEventListener("resize", schedule);
		vv.addEventListener("scroll", schedule);
		document.addEventListener("focusin", schedule);
		document.addEventListener("focusout", settle);
		window.addEventListener("pageshow", schedule);
		window.addEventListener("orientationchange", settle);
		return () => {
			if (raf) cancelAnimationFrame(raf);
			settleTimers.forEach(clearTimeout);
			vv.removeEventListener("resize", schedule);
			vv.removeEventListener("scroll", schedule);
			document.removeEventListener("focusin", schedule);
			document.removeEventListener("focusout", settle);
			window.removeEventListener("pageshow", schedule);
			window.removeEventListener("orientationchange", settle);
			root.style.removeProperty("--keyboard-inset");
			root.removeAttribute("data-keyboard-open");
		};
	}, []);
}
