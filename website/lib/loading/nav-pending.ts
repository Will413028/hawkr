const ATTR = "data-nav-pending";

const REVEAL_DELAY_MS = 250;

const MIN_VISIBLE_FOR_SWEEP_MS = REVEAL_DELAY_MS + 80;
const DONE_VISIBLE_MS = 220;
const ABORT_VISIBLE_MS = 200;

export interface EndNavPendingOptions {
	abort?: boolean;
}

let activeCount = 0;
let clearTimer: ReturnType<typeof setTimeout> | null = null;

let pendingSince = 0;

function root(): HTMLElement | null {
	return typeof document === "undefined" ? null : document.documentElement;
}

export function beginNavPending(): (options?: EndNavPendingOptions) => void {
	const el = root();
	if (!el) return () => {};

	installLifecycleGuard();
	activeCount += 1;
	if (clearTimer !== null) {
		clearTimeout(clearTimer);
		clearTimer = null;
	}
	if (el.getAttribute(ATTR) !== "") {
		el.setAttribute(ATTR, "");
		pendingSince = Date.now();
	}

	let ended = false;
	return (options) => {
		if (ended) return;
		ended = true;
		activeCount = Math.max(0, activeCount - 1);
		if (activeCount > 0) return;
		const rootEl = root();
		if (rootEl?.getAttribute(ATTR) !== "") return;
		if (Date.now() - pendingSince < MIN_VISIBLE_FOR_SWEEP_MS) {
			rootEl.removeAttribute(ATTR);
			return;
		}
		const phase = options?.abort ? "abort" : "done";
		rootEl.setAttribute(ATTR, phase);
		clearTimer = setTimeout(
			() => {
				clearTimer = null;
				if (activeCount === 0) root()?.removeAttribute(ATTR);
			},
			phase === "abort" ? ABORT_VISIBLE_MS : DONE_VISIBLE_MS,
		);
	};
}

const ROUTER_COMMIT_POLL_MS = 120;

const ROUTER_HOLD_FUSE_MS = 4000;

let routerHoldEnd: ((options?: EndNavPendingOptions) => void) | null = null;
let routerHoldSource = "";
let routerHoldDeadline = 0;
let routerHoldTimer: ReturnType<typeof setTimeout> | null = null;
let lifecycleGuardInstalled = false;

function installLifecycleGuard() {
	if (lifecycleGuardInstalled || typeof window === "undefined") return;
	lifecycleGuardInstalled = true;
	window.addEventListener("pagehide", () => {
		if (routerHoldTimer !== null) {
			clearTimeout(routerHoldTimer);
			routerHoldTimer = null;
		}
		routerHoldEnd = null;
		activeCount = 0;
		if (clearTimer !== null) {
			clearTimeout(clearTimer);
			clearTimer = null;
		}
		root()?.removeAttribute(ATTR);
	});
}

export function beginRouterTransitionPending(
	href: string,
	navigationType?: string,
): void {
	if (typeof window === "undefined" || !root()) return;
	if (navigationType === "traverse") return;
	let target: string;
	try {
		target = new URL(href, window.location.href).href;
	} catch {
		return;
	}
	if (target === window.location.href) return;
	installLifecycleGuard();
	routerHoldDeadline = Date.now() + ROUTER_HOLD_FUSE_MS;
	if (routerHoldEnd) return;
	routerHoldSource = window.location.href;
	routerHoldEnd = beginNavPending();
	const tick = () => {
		routerHoldTimer = null;
		if (!routerHoldEnd) return;
		if (window.location.href !== routerHoldSource) {
			routerHoldEnd();
			routerHoldEnd = null;
			return;
		}
		if (Date.now() >= routerHoldDeadline) {
			routerHoldEnd({ abort: true });
			routerHoldEnd = null;
			return;
		}
		routerHoldTimer = setTimeout(tick, ROUTER_COMMIT_POLL_MS);
	};
	routerHoldTimer = setTimeout(tick, ROUTER_COMMIT_POLL_MS);
}

export function __resetNavPendingForTest() {
	activeCount = 0;
	pendingSince = 0;
	if (clearTimer !== null) {
		clearTimeout(clearTimer);
		clearTimer = null;
	}
	if (routerHoldTimer !== null) {
		clearTimeout(routerHoldTimer);
		routerHoldTimer = null;
	}
	routerHoldEnd = null;
	routerHoldSource = "";
	routerHoldDeadline = 0;
	root()?.removeAttribute(ATTR);
}
