"use client";

import * as React from "react";

export type ComposerAxis = "block" | "inline";

interface AxisOps {
	get(el: HTMLTextAreaElement): number;
	set(el: HTMLTextAreaElement, next: number): void;

	scrollTo(el: HTMLTextAreaElement, next: number): void;

	viewport(el: HTMLTextAreaElement): number;

	content(el: HTMLTextAreaElement): number;

	stride(el: HTMLTextAreaElement, style: CSSStyleDeclaration): number;

	caretExtent(style: CSSStyleDeclaration): number;

	caret(mirrorMarker: HTMLSpanElement, style: CSSStyleDeclaration): number;

	mirrorCss(el: HTMLTextAreaElement, style: CSSStyleDeclaration): string;
}

const CARET_LOOKAHEAD_PX = 24;

const AXES: Record<ComposerAxis, AxisOps> = {
	block: {
		get: (el) => el.scrollTop,
		set: (el, next) => {
			el.scrollTop = next;
		},
		scrollTo: (el, next) => el.scrollTo({ top: next, behavior: "smooth" }),
		viewport: (el) => el.clientHeight,
		content: (el) => el.scrollHeight,
		stride: (_el, style) => Number.parseFloat(style.lineHeight) || 20,
		caretExtent: (style) => Number.parseFloat(style.lineHeight) || 20,
		caret: (m, style) =>
			(Number.parseFloat(style.paddingTop) || 0) + m.offsetTop,
		mirrorCss: (el, style) => {
			const padLeft = Number.parseFloat(style.paddingLeft) || 0;
			const padRight = Number.parseFloat(style.paddingRight) || 0;
			return (
				"white-space:pre-wrap;overflow-wrap:break-word;" +
				`width:${el.clientWidth - padLeft - padRight}px;`
			);
		},
	},
	inline: {
		get: (el) => el.scrollLeft,
		set: (el, next) => {
			el.scrollLeft = next;
		},
		scrollTo: (el, next) => el.scrollTo({ left: next, behavior: "smooth" }),
		viewport: (el) => el.clientWidth,
		content: (el) => el.scrollWidth,
		stride: (el) => Math.max(48, el.clientWidth * 0.6),
		caretExtent: () => CARET_LOOKAHEAD_PX,
		caret: (m, style) =>
			(Number.parseFloat(style.paddingLeft) || 0) + m.offsetLeft,
		mirrorCss: () => "white-space:pre;width:max-content;",
	},
};

const IDLE_START_MS = 3_000;
const LINE_HOLD_MS = 2_400;
const END_HOLD_MS = 3_600;

function useIdleReveal(
	ref: React.RefObject<HTMLTextAreaElement | null>,
	value: string,
	axis: ComposerAxis,
): void {
	// biome-ignore lint/correctness/useExhaustiveDependencies: value re-arms the cycle rather than being read inside — a new draft is new content to reveal, and the idle countdown has to restart from the last edit.
	React.useEffect(() => {
		const el = ref.current;
		if (!el) return;
		const ops = AXES[axis];
		if (
			window.matchMedia("(prefers-reduced-motion: reduce)").matches ||
			ops.content(el) <= ops.viewport(el)
		) {
			return;
		}

		const stride = ops.stride(el, window.getComputedStyle(el));
		let timer: number | undefined;
		let stopped = false;

		const step = () => {
			if (stopped || document.activeElement === el) return;
			const maxScroll = ops.content(el) - ops.viewport(el);
			const atEnd = ops.get(el) >= maxScroll - 1;
			const next = atEnd ? 0 : Math.min(ops.get(el) + stride, maxScroll);
			ops.scrollTo(el, next);
			timer = window.setTimeout(
				step,
				next >= maxScroll - 1 ? END_HOLD_MS : LINE_HOLD_MS,
			);
		};

		const stop = () => {
			stopped = true;
			if (timer !== undefined) window.clearTimeout(timer);
		};
		const restart = () => {
			stop();
			stopped = false;
			timer = window.setTimeout(step, IDLE_START_MS);
		};

		el.addEventListener("focus", stop);
		el.addEventListener("pointerenter", stop);
		el.addEventListener("pointerdown", stop);
		el.addEventListener("blur", restart);

		if (document.activeElement !== el) restart();

		return () => {
			stop();
			el.removeEventListener("focus", stop);
			el.removeEventListener("pointerenter", stop);
			el.removeEventListener("pointerdown", stop);
			el.removeEventListener("blur", restart);
		};
	}, [ref, value, axis]);
}

let mirror: HTMLDivElement | null = null;
let marker: HTMLSpanElement | null = null;

function measureCaret(
	el: HTMLTextAreaElement,
	style: CSSStyleDeclaration,
	axis: ComposerAxis,
): number {
	if (!mirror || !marker) {
		mirror = document.createElement("div");
		mirror.setAttribute("aria-hidden", "true");
		marker = document.createElement("span");
		marker.textContent = "​";
		document.body.appendChild(mirror);
	}

	mirror.style.cssText =
		"position:absolute;top:-9999px;left:0;visibility:hidden;pointer-events:none;" +
		"margin:0;padding:0;border:0;box-sizing:content-box;" +
		`font:${style.font};letter-spacing:${style.letterSpacing};` +
		`text-transform:${style.textTransform};` +
		AXES[axis].mirrorCss(el, style);
	mirror.textContent = el.value.slice(0, el.selectionEnd);
	mirror.appendChild(marker);

	return AXES[axis].caret(marker, style);
}

export function useComposerScroll(
	ref: React.RefObject<HTMLTextAreaElement | null>,

	value: string,

	axis: ComposerAxis = "block",
): void {
	useIdleReveal(ref, value, axis);

	const composingRef = React.useRef(false);

	React.useEffect(() => {
		const el = ref.current;
		if (!el) return;
		const start = () => {
			composingRef.current = true;
		};
		const end = () => {
			composingRef.current = false;
		};
		el.addEventListener("compositionstart", start);
		el.addEventListener("compositionend", end);
		return () => {
			el.removeEventListener("compositionstart", start);
			el.removeEventListener("compositionend", end);
		};
	}, [ref]);

	// biome-ignore lint/correctness/useExhaustiveDependencies: value is the re-run trigger, not a value read inside — the text itself lives in the DOM node. It must stay: React's write to `.value` is what resets the scroll offset, and this is what undoes it.
	React.useLayoutEffect(() => {
		const el = ref.current;
		if (!el || composingRef.current) return;
		if (document.activeElement !== el || el.clientWidth === 0) return;

		const ops = AXES[axis];
		const style = window.getComputedStyle(el);
		const extent = ops.caretExtent(style);
		if (!Number.isFinite(extent)) return;

		const caret = measureCaret(el, style, axis);
		const offset = ops.get(el);
		if (caret < offset) {
			ops.set(el, caret);
		} else if (caret + extent > offset + ops.viewport(el)) {
			ops.set(el, caret + extent - ops.viewport(el));
		}
	}, [ref, value, axis]);
}
