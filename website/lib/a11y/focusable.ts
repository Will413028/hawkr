export const FOCUSABLE_SELECTOR = [
	"a[href]",
	"button:not([disabled])",
	"input:not([disabled])",
	"select:not([disabled])",
	"textarea:not([disabled])",
	'[tabindex]:not([tabindex="-1"])',
	'[contenteditable="true"]',
].join(",");

function isRendered(element: HTMLElement): boolean {
	if (element.hidden || element.closest("[hidden]")) return false;
	if (element.getClientRects().length > 0) return true;
	if (typeof navigator !== "undefined" && /jsdom/i.test(navigator.userAgent)) {
		const style = window.getComputedStyle(element);
		return style.display !== "none" && style.visibility !== "hidden";
	}
	return false;
}

export function getFocusableElements(root: HTMLElement): HTMLElement[] {
	return Array.from(
		root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
	).filter(
		(element) =>
			isRendered(element) && !element.closest('[inert], [aria-hidden="true"]'),
	);
}

export function wrapTabFocus(
	event: KeyboardEvent | React.KeyboardEvent,
	root: HTMLElement,
): boolean {
	const focusable = getFocusableElements(root);
	const active = document.activeElement as HTMLElement | null;
	if (focusable.length === 0) {
		event.preventDefault();
		root.focus({ preventScroll: true });
		return true;
	}
	const inside = active ? root.contains(active) : false;
	if (active && !inside && active !== document.body) return false;
	const index = active ? focusable.indexOf(active) : -1;
	if (event.shiftKey && (index <= 0 || !inside)) {
		event.preventDefault();
		focusable.at(-1)?.focus();
		return true;
	}
	if (!event.shiftKey && (index === focusable.length - 1 || !inside)) {
		event.preventDefault();
		focusable[0]?.focus();
		return true;
	}
	return false;
}
