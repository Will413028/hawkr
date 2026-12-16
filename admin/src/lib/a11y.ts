import {
	createContext,
	type KeyboardEvent as ReactKeyboardEvent,
	type RefObject,
	useCallback,
	useContext,
	useEffect,
	useRef,
} from "react";

export function onActivateKey(handler: () => void) {
	return (event: ReactKeyboardEvent) => {
		if (event.key === "Enter" || event.key === " ") {
			event.preventDefault();
			handler();
		}
	};
}

const alwaysActive = () => true;

export function useEscapeKey(
	onEscape: () => void,
	enabled = true,
	isActive: () => boolean = alwaysActive,
) {
	const cb = useRef(onEscape);
	cb.current = onEscape;
	const active = useRef(isActive);
	active.current = isActive;
	useEffect(() => {
		if (!enabled) return;
		const handler = (event: KeyboardEvent) => {
			if (event.key === "Escape" && active.current()) cb.current();
		};
		document.addEventListener("keydown", handler);
		return () => document.removeEventListener("keydown", handler);
	}, [enabled]);
}

export function useFocusTrap<T extends HTMLElement>(
	ref: RefObject<T | null>,
	enabled = true,
	isActive: () => boolean = alwaysActive,
) {
	const active = useRef(isActive);
	active.current = isActive;
	const returnFocusRef = useRef<HTMLElement | null>(null);
	const effectGenerationRef = useRef(0);

	useEffect(() => {
		if (!enabled) return;
		const container = ref.current;
		if (!container) return;
		const effectGeneration = ++effectGenerationRef.current;
		const activeElement = document.activeElement as HTMLElement | null;
		if (activeElement && !container.contains(activeElement)) {
			returnFocusRef.current = activeElement;
		}
		const selector =
			'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';
		const getItems = () =>
			Array.from(container.querySelectorAll<HTMLElement>(selector)).filter(
				(el) => el.offsetParent !== null,
			);
		(getItems()[0] ?? container).focus();
		const handleKeyDown = (event: KeyboardEvent) => {
			if (event.key !== "Tab" || !active.current()) return;
			const items = getItems();
			if (items.length === 0) {
				event.preventDefault();
				return;
			}
			const first = items[0];
			const last = items[items.length - 1];
			if (event.shiftKey && document.activeElement === first) {
				event.preventDefault();
				last.focus();
			} else if (!event.shiftKey && document.activeElement === last) {
				event.preventDefault();
				first.focus();
			}
		};
		container.addEventListener("keydown", handleKeyDown);
		return () => {
			container.removeEventListener("keydown", handleKeyDown);
			queueMicrotask(() => {
				if (effectGenerationRef.current !== effectGeneration) return;
				const returnFocus = returnFocusRef.current;
				if (
					returnFocus &&
					document.contains(returnFocus) &&
					!returnFocus.inert
				) {
					returnFocus.focus();
				}
			});
		};
	}, [enabled, ref]);
}

export const MODAL_EXEMPT_ATTRIBUTE = "data-modal-exempt";

interface SavedState {
	inert: boolean;
	ariaHidden: string | null;
}

interface ModalEntry {
	id: object;

	parent: object | null;
	overlay: HTMLElement;
}

const modalStack: ModalEntry[] = [];

const originals = new Map<HTMLElement, SavedState>();
let savedBodyOverflow: string | null = null;

const modalListeners = new Set<() => void>();

export function subscribeModalStack(listener: () => void): () => void {
	modalListeners.add(listener);
	return () => modalListeners.delete(listener);
}

export function getTopModalOverlay(): HTMLElement | null {
	return modalStack[modalStack.length - 1]?.overlay ?? null;
}

function notifyModalStack() {
	for (const listener of modalListeners) listener();
}

export const ModalParentContext = createContext<object | null>(null);

function isDescendantOf(entry: ModalEntry, ancestor: object): boolean {
	let parent: object | null = entry.parent;
	while (parent) {
		if (parent === ancestor) return true;
		parent = modalStack.find((e) => e.id === parent)?.parent ?? null;
	}
	return false;
}

function pushModal(entry: ModalEntry) {
	const firstDescendant = modalStack.findIndex((e) =>
		isDescendantOf(e, entry.id),
	);
	if (firstDescendant >= 0) modalStack.splice(firstDescendant, 0, entry);
	else modalStack.push(entry);
}

function restoreIsolated() {
	for (const [element, previous] of originals) {
		element.inert = previous.inert;
		if (previous.ariaHidden === null) element.removeAttribute("aria-hidden");
		else element.setAttribute("aria-hidden", previous.ariaHidden);
	}
	originals.clear();
}

function applyIsolation() {
	restoreIsolated();
	const top = modalStack[modalStack.length - 1];
	if (!top) {
		if (savedBodyOverflow !== null) {
			document.body.style.overflow = savedBodyOverflow;
			savedBodyOverflow = null;
		}
		return;
	}
	if (savedBodyOverflow === null) {
		savedBodyOverflow = document.body.style.overflow;
	}
	document.body.style.overflow = "hidden";

	let current: HTMLElement = top.overlay;
	let parent = current.parentElement;
	while (parent) {
		for (const sibling of Array.from(parent.children)) {
			if (!(sibling instanceof HTMLElement) || sibling === current) continue;
			if (sibling.hasAttribute(MODAL_EXEMPT_ATTRIBUTE)) continue;
			if (!originals.has(sibling)) {
				originals.set(sibling, {
					inert: sibling.inert,
					ariaHidden: sibling.getAttribute("aria-hidden"),
				});
			}
			sibling.inert = true;
			sibling.setAttribute("aria-hidden", "true");
		}
		if (parent === document.body) break;
		current = parent;
		parent = parent.parentElement;
	}
}

export function useModalStack<T extends HTMLElement>(
	overlayRef: RefObject<T | null>,
	enabled = true,
): { isTopmost: () => boolean; id: object } {
	const idRef = useRef<object>({});
	const parent = useContext(ModalParentContext);
	useEffect(() => {
		if (!enabled) return;
		const overlay = overlayRef.current;
		if (!overlay) return;
		const entry: ModalEntry = { id: idRef.current, parent, overlay };
		pushModal(entry);
		applyIsolation();
		notifyModalStack();
		return () => {
			const index = modalStack.indexOf(entry);
			if (index >= 0) modalStack.splice(index, 1);
			applyIsolation();
			notifyModalStack();
		};
	}, [enabled, overlayRef, parent]);
	const isTopmost = useCallback(
		() => modalStack[modalStack.length - 1]?.id === idRef.current,
		[],
	);
	return { isTopmost, id: idRef.current };
}
