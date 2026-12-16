"use client";

import * as React from "react";

export type TextScale = "sm" | "md" | "lg";

export const TEXT_SCALES: readonly TextScale[] = ["sm", "md", "lg"];

export const TEXT_SCALE_STORAGE_KEY = "hk:text-scale";

export const TEXT_SCALE_ATTRIBUTE = "data-text-scale";

export const TEXT_SCALE_EVENT = "hk:text-scale-change";

export const TEXT_SCALE_LABELS: Record<TextScale, string> = {
	sm: "小",
	md: "中",
	lg: "大",
};

function isTextScale(value: unknown): value is TextScale {
	return value === "sm" || value === "md" || value === "lg";
}

export const TEXT_SCALE_BOOT_SCRIPT = `try {
  var v = localStorage.getItem(${JSON.stringify(TEXT_SCALE_STORAGE_KEY)});
  if (v === 'sm' || v === 'lg') {
    document.documentElement.setAttribute(${JSON.stringify(TEXT_SCALE_ATTRIBUTE)}, v);
  } else {
    document.documentElement.removeAttribute(${JSON.stringify(TEXT_SCALE_ATTRIBUTE)});
  }
} catch (e) {}`;

export function getTextScale(): TextScale {
	if (typeof document === "undefined") return "md";
	const value = document.documentElement.getAttribute(TEXT_SCALE_ATTRIBUTE);
	return isTextScale(value) ? value : "md";
}

function getServerTextScale(): TextScale {
	return "md";
}

export function setTextScale(scale: TextScale): void {
	if (typeof document === "undefined") return;
	const root = document.documentElement;
	if (scale === "md") {
		root.removeAttribute(TEXT_SCALE_ATTRIBUTE);
	} else {
		root.setAttribute(TEXT_SCALE_ATTRIBUTE, scale);
	}
	try {
		localStorage.setItem(TEXT_SCALE_STORAGE_KEY, scale);
	} catch {}
	window.dispatchEvent(new CustomEvent(TEXT_SCALE_EVENT, { detail: scale }));
}

export function nextTextScale(scale: TextScale): TextScale {
	if (scale === "md") return "lg";
	if (scale === "lg") return "sm";
	return "md";
}

function subscribe(onStoreChange: () => void): () => void {
	window.addEventListener(TEXT_SCALE_EVENT, onStoreChange);
	window.addEventListener("storage", onStoreChange);
	return () => {
		window.removeEventListener(TEXT_SCALE_EVENT, onStoreChange);
		window.removeEventListener("storage", onStoreChange);
	};
}

export interface TextScaleControls {
	scale: TextScale;
	setScale: (scale: TextScale) => void;
	cycle: () => void;
}

export function useTextScale(): TextScaleControls {
	const stored = React.useSyncExternalStore(
		subscribe,
		getTextScale,
		getServerTextScale,
	);
	const [mounted, setMounted] = React.useState(false);
	React.useEffect(() => setMounted(true), []);
	const scale = mounted ? stored : "md";

	const setScale = React.useCallback((next: TextScale) => {
		setTextScale(next);
	}, []);

	const cycle = React.useCallback(() => {
		setTextScale(nextTextScale(getTextScale()));
	}, []);

	return { scale, setScale, cycle };
}
